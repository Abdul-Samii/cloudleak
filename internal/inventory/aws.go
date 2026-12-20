package inventory

import (
	"context"
	"errors"
	"net/http"
	"os"
	"regexp"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/aws/retry"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials/ssocreds"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/sso"
	"github.com/aws/aws-sdk-go-v2/service/ssooidc"
	"github.com/aws/aws-sdk-go-v2/service/sts"
	"github.com/aws/smithy-go"
	"github.com/aws/smithy-go/logging"
)

type AWSOptions struct {
	Profile, Account string
	Regions          []string
}

var accountID = regexp.MustCompile("^[0-9]{12}$")
var ErrIdentity = errors.New("unable to verify AWS identity")
var errMalformed = errors.New("invalid response")
var errPagination = errors.New("repeated pagination token")

type identityClient interface {
	GetCallerIdentity(context.Context, *sts.GetCallerIdentityInput, ...func(*sts.Options)) (*sts.GetCallerIdentityOutput, error)
}
type ec2Client interface {
	ec2.DescribeVolumesAPIClient
	DescribeAddresses(context.Context, *ec2.DescribeAddressesInput, ...func(*ec2.Options)) (*ec2.DescribeAddressesOutput, error)
}

// Use only the selected profile or its named SSO session. No external
// processes, metadata service, role assumption or configured endpoint URLs.
func Live(ctx context.Context, o AWSOptions) (Snapshot, error) {
	if strings.TrimSpace(o.Profile) == "" || !accountID.MatchString(o.Account) || len(o.Regions) == 0 {
		return Snapshot{}, errors.New("require profile, region and 12-digit expected account")
	}
	for _, region := range o.Regions {
		if !RegionName.MatchString(region) {
			return Snapshot{}, errors.New("invalid region")
		}
	}
	for _, key := range []string{"AWS_ACCESS_KEY_ID", "AWS_ACCESS_KEY", "AWS_SECRET_ACCESS_KEY", "AWS_SECRET_KEY", "AWS_SESSION_TOKEN", "AWS_SECURITY_TOKEN"} {
		if os.Getenv(key) != "" {
			return Snapshot{}, errors.New("environment credentials are not allowed in AWS mode")
		}
	}
	profile, err := config.LoadSharedConfigProfile(ctx, o.Profile)
	if err != nil {
		return Snapshot{}, errors.New("cannot load shared AWS profile")
	}
	cfg := aws.Config{
		Region:     o.Regions[0],
		Logger:     logging.Nop{},
		HTTPClient: &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		Retryer:    standardRetry,
	}
	cfg.Credentials, err = profileProvider(profile, o.Account, cfg)
	if err != nil {
		return Snapshot{}, err
	}
	return collect(ctx, o, sts.NewFromConfig(cfg), func(region string) ec2Client {
		regional := cfg
		regional.Region = region
		return ec2.NewFromConfig(regional)
	})
}

// Keep the identity provider region independent of the EC2 scan regions.
// Only the SDK's named session token cache is used for SSO refresh.
func profileProvider(p config.SharedConfig, account string, cfg aws.Config) (aws.CredentialsProvider, error) {
	invalid := errors.New("require resolved credentials or a named IAM Identity Center session")
	if p.RoleARN != "" || p.CredentialProcess != "" || p.WebIdentityTokenFile != "" || p.CredentialSource != "" || p.SourceProfileName != "" {
		return nil, invalid
	}
	if p.SSOSessionName == "" {
		if !p.Credentials.HasKeys() || p.SSOStartURL != "" || p.SSOAccountID != "" || p.SSORoleName != "" {
			return nil, invalid
		}
		return aws.CredentialsProviderFunc(func(context.Context) (aws.Credentials, error) { return p.Credentials, nil }), nil
	}
	session := p.SSOSession
	if session == nil || session.SSOStartURL == "" || !RegionName.MatchString(session.SSORegion) || p.SSORoleName == "" || p.Credentials.HasKeys() {
		return nil, invalid
	}
	if p.SSOAccountID != account {
		return nil, errors.New("SSO profile account mismatch; scan cancelled")
	}
	path, err := ssocreds.StandardCachedTokenFilepath(p.SSOSessionName)
	if err != nil {
		return nil, errors.New("cannot locate SSO session cache")
	}
	cfg.Region = session.SSORegion
	tokens := ssocreds.NewSSOTokenProvider(ssooidc.NewFromConfig(cfg), path)
	provider := ssocreds.New(sso.NewFromConfig(cfg), account, p.SSORoleName, session.SSOStartURL, func(o *ssocreds.Options) { o.SSOTokenProvider = tokens })
	return aws.NewCredentialsCache(provider), nil
}

func boundAttempts(s *retry.StandardOptions) { s.MaxAttempts = 3 }

func standardRetry() aws.Retryer {
	return retry.NewStandard(boundAttempts)
}

func collect(ctx context.Context, o AWSOptions, id identityClient, client func(string) ec2Client) (Snapshot, error) {
	f := Snapshot{Source: "live"}
	who, err := id.GetCallerIdentity(ctx, &sts.GetCallerIdentityInput{})
	if err != nil || who == nil || !accountID.MatchString(aws.ToString(who.Account)) {
		return Snapshot{}, ErrIdentity
	}
	if *who.Account != o.Account {
		return Snapshot{}, errors.New("AWS account mismatch; EC2 scan cancelled")
	}
	seen := map[string]bool{}
	for _, region := range o.Regions {
		if seen[region] {
			continue
		}
		seen[region] = true
		c := client(region)
		r := Region{Name: region}
		r.Volumes, err = volumes(ctx, c, region)
		r.VolumesFailed = err != nil
		r.VolumeError = errorCode(err)
		r.Addresses, err = addresses(ctx, c, region)
		r.AddressesFailed = err != nil
		r.AddressError = errorCode(err)
		f.Regions = append(f.Regions, r)
	}
	return f, nil
}

func errorCode(err error) string {
	var api smithy.APIError
	switch {
	case err == nil:
		return ""
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.Is(err, context.Canceled):
		return "cancelled"
	case errors.Is(err, errMalformed):
		return "malformed_response"
	case errors.Is(err, errPagination):
		return "pagination_cycle"
	case errors.As(err, &api):
		switch api.ErrorCode() {
		case "UnauthorizedOperation", "AccessDenied", "AccessDeniedException", "AuthFailure", "Client.UnauthorizedOperation":
			return "access_denied"
		case "Throttling", "ThrottlingException", "RequestLimitExceeded", "TooManyRequestsException":
			return "throttled"
		}
	}
	return "request_failed"
}

func volumes(ctx context.Context, c ec2Client, region string) ([]Volume, error) {
	var result []Volume
	ids, tokens := map[string]bool{}, map[string]bool{}
	pages := ec2.NewDescribeVolumesPaginator(c, &ec2.DescribeVolumesInput{MaxResults: aws.Int32(500), IncludeManagedResources: aws.Bool(true)})
	for pages.HasMorePages() {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		page, err := pages.NextPage(ctx)
		if err != nil {
			return result, err
		}
		if page.Volumes == nil {
			return result, errMalformed
		}
		for _, item := range page.Volumes {
			v := mapVolume(item, region)
			if !volumeID.MatchString(v.ID) || ids[v.ID] {
				return result, errMalformed
			}
			ids[v.ID] = true
			result = append(result, v)
		}
		if token := aws.ToString(page.NextToken); token != "" {
			if tokens[token] {
				return result, errPagination
			}
			tokens[token] = true
		}
	}
	return result, nil
}

func addresses(ctx context.Context, c ec2Client, region string) ([]Address, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	page, err := c.DescribeAddresses(ctx, &ec2.DescribeAddressesInput{})
	if err != nil {
		return nil, err
	}
	if page == nil || page.Addresses == nil {
		return nil, errMalformed
	}
	var result []Address
	ids := map[string]bool{}
	var malformed error
	for _, item := range page.Addresses {
		a := mapAddress(item, region)
		if !addressID.MatchString(a.ID) || ids[a.ID] {
			malformed = errMalformed
			if a.ID == "" {
				result = append(result, a)
			}
			continue
		}
		ids[a.ID] = true
		result = append(result, a)
	}
	return result, malformed
}
