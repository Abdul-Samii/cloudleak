package inventory

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"
	"github.com/aws/aws-sdk-go-v2/service/sts"
	"github.com/aws/smithy-go"
)

const testAccount = "000000000000"

type fakeID struct {
	account string
	err     error
}

func (f fakeID) GetCallerIdentity(context.Context, *sts.GetCallerIdentityInput, ...func(*sts.Options)) (*sts.GetCallerIdentityOutput, error) {
	return &sts.GetCallerIdentityOutput{Account: &f.account}, f.err
}

type fakeEC2 struct {
	pages                 []string
	volumeErr, addressErr error
	calls                 []string
}

func (f *fakeEC2) DescribeVolumes(ctx context.Context, in *ec2.DescribeVolumesInput, _ ...func(*ec2.Options)) (*ec2.DescribeVolumesOutput, error) {
	f.calls = append(f.calls, "volumes:"+aws.ToString(in.NextToken))
	if f.volumeErr != nil {
		return nil, f.volumeErr
	}
	var token *string
	if len(f.pages) > 0 {
		token = aws.String(f.pages[0])
		f.pages = f.pages[1:]
	}
	return &ec2.DescribeVolumesOutput{Volumes: []types.Volume{}, NextToken: token}, nil
}
func (f *fakeEC2) DescribeAddresses(context.Context, *ec2.DescribeAddressesInput, ...func(*ec2.Options)) (*ec2.DescribeAddressesOutput, error) {
	f.calls = append(f.calls, "addresses")
	return &ec2.DescribeAddressesOutput{Addresses: []types.Address{}}, f.addressErr
}
func TestIdentityGate(t *testing.T) {
	for _, id := range []fakeID{{account: "111111111111"}, {}, {err: errors.New("private")}} {
		_, err := collect(t.Context(), AWSOptions{Account: testAccount, Regions: []string{"eu-west-3"}}, id, func(string) ec2Client { t.Fatal("EC2 before verification"); return nil })
		if err == nil {
			t.Fatal("identity accepted")
		}
	}
}
func TestRejectEnvironment(t *testing.T) {
	o := AWSOptions{Profile: "test", Account: testAccount, Regions: []string{"eu-west-3"}}
	t.Setenv("AWS_ACCESS_KEY_ID", "synthetic")
	if _, err := Live(t.Context(), o); err == nil || err.Error() != "environment credentials are not allowed in AWS mode" {
		t.Fatal(err)
	}
}
func TestRegionsAndPagination(t *testing.T) {
	o := AWSOptions{Account: testAccount, Regions: []string{"eu-west-3", "us-east-1", "eu-west-3"}}
	first := &fakeEC2{pages: []string{"a", "b", "a"}}
	second := &fakeEC2{addressErr: &smithy.GenericAPIError{Code: "AccessDenied", Message: "private"}}
	var regions []string
	f, err := collect(t.Context(), o, fakeID{account: testAccount}, func(name string) ec2Client {
		regions = append(regions, name)
		if len(regions) == 1 {
			return first
		}
		if len(first.calls) != 4 {
			t.Error("out of order")
		}
		return second
	})
	if err != nil || !reflect.DeepEqual(regions, o.Regions[:2]) || !reflect.DeepEqual(first.calls, []string{"volumes:", "volumes:a", "volumes:b", "addresses"}) || f.Regions[0].VolumeError != "pagination_cycle" || f.Regions[0].AddressesFailed || f.Regions[1].AddressError != "access_denied" || f.Regions[1].VolumesFailed {
		t.Fatal(f, err, regions, first.calls)
	}
}
func TestRequestFailures(t *testing.T) {
	for _, tc := range []struct {
		err  error
		code string
	}{
		{context.DeadlineExceeded, "timeout"}, {context.Canceled, "cancelled"}, {&smithy.GenericAPIError{Code: "RequestLimitExceeded"}, "throttled"},
	} {
		c := &fakeEC2{volumeErr: tc.err}
		f, err := collect(t.Context(), AWSOptions{Account: testAccount, Regions: []string{"eu-west-3"}}, fakeID{account: testAccount}, func(string) ec2Client { return c })
		if err != nil || f.Regions[0].VolumeError != tc.code || f.Regions[0].AddressesFailed || len(c.calls) != 2 {
			t.Fatal(f, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	c := &fakeEC2{}
	if _, err := volumes(ctx, c, "eu-west-3"); !errors.Is(err, context.Canceled) || len(c.calls) != 0 {
		t.Fatal(err)
	}
}
func TestMapping(t *testing.T) {
	const region = "eu-west-3"
	item := types.Volume{AvailabilityZone: aws.String(region + "a"), CreateTime: aws.Time(time.Unix(1, 0)), Tags: []types.Tag{{Key: aws.String("private"), Value: aws.String("redacted")}, {Key: aws.String("cloudleak:keep"), Value: aws.String("True")}}}
	v := mapVolume(item, region)
	if v.Attachments != nil || v.Location != "regional" || v.IOPS != 0 || v.Throughput != 0 || len(v.Tags) != 1 || v.Tags["cloudleak:keep"] != "true" || v.Created.Unix() != 1 {
		t.Fatal(v)
	}
	item.OutpostArn = aws.String("test")
	item.Operator = &types.OperatorResponse{Managed: aws.Bool(true)}
	if v := mapVolume(item, region); !v.Managed || v.Location == "regional" {
		t.Fatal(v)
	}
	a := mapAddress(types.Address{NetworkInterfaceId: aws.String("test"), ServiceManaged: "nlb", CarrierIp: aws.String("test"), CustomerOwnedIpv4Pool: aws.String("test")}, region)
	if len(a.Associations) != 1 || a.Managed != "nlb" || !a.Carrier || !a.CustomerOwned || a.Location == "regional" {
		t.Fatal(a)
	}
}
