package inventory

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/aws/retry"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/sts"
	"github.com/aws/smithy-go/logging"
)

type localClient struct {
	host   string
	client *http.Client
}

func (c localClient) Do(r *http.Request) (*http.Response, error) {
	if r.URL.Host != c.host {
		return nil, fmt.Errorf("nonlocal request blocked")
	}
	return c.client.Do(r)
}

func localSDK(t *testing.T, handler http.HandlerFunc) aws.Config {
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	client := server.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return aws.Config{Region: "eu-west-3", HTTPClient: localClient{server.Listener.Addr().String(), client},
		BaseEndpoint: aws.String(server.URL), Credentials: aws.AnonymousCredentials{}, Logger: logging.Nop{},
		Retryer: func() aws.Retryer {
			return retry.NewStandard(boundAttempts, func(o *retry.StandardOptions) {
				o.Backoff = retry.BackoffDelayerFunc(func(int, error) (time.Duration, error) { return 0, nil })
			})
		}}
}

func TestSDKContract(t *testing.T) {
	var calls atomic.Int32
	cfg := localSDK(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/xml")
		if r.Method != "POST" || r.ParseForm() != nil {
			t.Error("expected query protocol POST")
		}
		n := calls.Add(1)
		actions := []string{"GetCallerIdentity", "DescribeVolumes", "DescribeVolumes", "DescribeAddresses"}
		if n > 4 || r.Form.Get("Action") != actions[n-1] {
			t.Error("unexpected operation", n, r.Form.Get("Action"))
			w.WriteHeader(400)
			return
		}
		switch n {
		case 1:
			fmt.Fprintf(w, "<GetCallerIdentityResponse><GetCallerIdentityResult><Account>%s</Account></GetCallerIdentityResult></GetCallerIdentityResponse>", testAccount)
		case 2, 3:
			next := "<nextToken>second</nextToken>"
			want := ""
			if n == 3 {
				next = ""
				want = "second"
			}
			if r.Form.Get("NextToken") != want || r.Form.Get("MaxResults") != "500" || r.Form.Get("IncludeManagedResources") != "true" {
				t.Error("invalid page request", r.Form)
			}
			fmt.Fprintf(w, `<DescribeVolumesResponse><volumeSet><item><volumeId>vol-%08d</volumeId><status>available</status><attachmentSet/><size>10</size><volumeType>gp3</volumeType><iops>3000</iops><throughput>125</throughput><availabilityZone>eu-west-3a</availabilityZone></item></volumeSet>%s</DescribeVolumesResponse>`, n, next)
		case 4:
			fmt.Fprint(w, `<DescribeAddressesResponse><addressesSet>
 <item><allocationId>eipalloc-00000001</allocationId><domain>vpc</domain><publicIpv4Pool>amazon</publicIpv4Pool><networkBorderGroup>eu-west-3</networkBorderGroup></item>
 <item><allocationId>eipalloc-00000002</allocationId><networkInterfaceId>test</networkInterfaceId></item>
 <item><allocationId>eipalloc-00000003</allocationId><serviceManaged>nlb</serviceManaged></item>
 </addressesSet></DescribeAddressesResponse>`)
		}
	})
	f, err := collect(t.Context(), AWSOptions{Account: testAccount, Regions: []string{cfg.Region}}, sts.NewFromConfig(cfg), func(string) ec2Client { return ec2.NewFromConfig(cfg) })
	if err != nil || calls.Load() != 4 {
		t.Fatal(err, calls.Load(), f)
	}
	r := f.Regions[0]
	if r.VolumesFailed || r.AddressesFailed || len(r.Volumes) != 2 || len(r.Addresses) != 3 {
		t.Fatal(r)
	}
	v, a := r.Volumes[0], r.Addresses[0]
	if v.State != "available" || v.Attachments == nil || v.Location != "regional" || v.IOPS != 3000 || v.Throughput != 125 || v.Size != 10 || v.Type != "gp3" || a.Domain != "vpc" || a.Pool != "amazon" || a.Location != "regional" || a.Associations == nil || len(r.Addresses[1].Associations) != 1 || r.Addresses[2].Managed != "nlb" {
		t.Fatalf("%+v", r)
	}
}

func TestHTTPFailures(t *testing.T) {
	for _, tc := range []struct {
		name       string
		status     int
		body, code string
		attempts   int32
	}{
		{"denied", 403, "<Response><Errors><Error><Code>UnauthorizedOperation</Code></Error></Errors></Response>", "access_denied", 1},
		{"throttle", 503, "<Response><Errors><Error><Code>RequestLimitExceeded</Code></Error></Errors></Response>", "throttled", 3},
		{"identity", 200, "<DescribeAddressesResponse><addressesSet><item><domain>vpc</domain></item></addressesSet></DescribeAddressesResponse>", "malformed_response", 1},
		{"duplicate", 200, "<DescribeAddressesResponse><addressesSet><item><allocationId>eipalloc-00000001</allocationId></item><item><allocationId>eipalloc-00000001</allocationId></item></addressesSet></DescribeAddressesResponse>", "malformed_response", 1},
		{"missing", 200, "<DescribeAddressesResponse/>", "malformed_response", 1},
		{"empty", 200, "<DescribeAddressesResponse><addressesSet/></DescribeAddressesResponse>", "", 1},
		{"broken", 200, "<DescribeAddressesResponse><addressesSet>", "request_failed", 1},
		{"timeout", 0, "", "timeout", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			cfg := localSDK(t, func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.FormValue("Action") != "DescribeAddresses" {
					t.Error("unexpected action")
				}
				if tc.status == 0 {
					select {
					case <-r.Context().Done():
					case <-time.After(time.Second):
					}
					return
				}
				w.Header().Set("Content-Type", "text/xml")
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.body)
			})
			ctx, cancel := context.WithTimeout(t.Context(), 250*time.Millisecond)
			defer cancel()
			_, err := addresses(ctx, ec2.NewFromConfig(cfg), cfg.Region)
			if calls.Load() != tc.attempts || errorCode(err) != tc.code {
				t.Errorf("%d calls, code %q, err %v", calls.Load(), errorCode(err), err)
			}
		})
	}
}
