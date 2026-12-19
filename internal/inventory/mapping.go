package inventory

import (
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"
)

func protection(tags []types.Tag) map[string]string {
	const key = "cloudleak:keep"
	for _, tag := range tags {
		if aws.ToString(tag.Key) == key && strings.EqualFold(aws.ToString(tag.Value), "true") {
			return map[string]string{key: "true"}
		}
	}
	return nil
}

func mapVolume(item types.Volume, region string) Volume {
	v := Volume{ID: aws.ToString(item.VolumeId), State: string(item.State), Type: string(item.VolumeType),
		Size: int64(aws.ToInt32(item.Size)), IOPS: int64(aws.ToInt32(item.Iops)), Throughput: int64(aws.ToInt32(item.Throughput)),
		Created: aws.ToTime(item.CreateTime), Tags: protection(item.Tags)}
	if item.Attachments != nil {
		v.Attachments = make([]string, len(item.Attachments))
	}
	if item.Operator != nil {
		v.Managed = aws.ToBool(item.Operator.Managed) || item.Operator.Principal != nil
	}
	zone, matches := strings.CutPrefix(aws.ToString(item.AvailabilityZone), region)
	if matches && len(zone) == 1 && zone[0] >= 'a' && zone[0] <= 'z' && item.OutpostArn == nil && item.MultiAvailabilityZoneConfiguration == nil {
		v.Location = "regional"
	}
	return v
}

func mapAddress(item types.Address, region string) Address {
	a := Address{ID: aws.ToString(item.AllocationId), Domain: string(item.Domain), Pool: aws.ToString(item.PublicIpv4Pool),
		Managed: string(item.ServiceManaged), Carrier: item.CarrierIp != nil, CustomerOwned: item.CustomerOwnedIp != nil || item.CustomerOwnedIpv4Pool != nil,
		Tags: protection(item.Tags), Associations: []string{}}
	if aws.ToString(item.NetworkBorderGroup) == region {
		a.Location = "regional"
	}
	for _, field := range []struct {
		name  string
		value *string
	}{
		{"association", item.AssociationId}, {"instance", item.InstanceId}, {"network_interface", item.NetworkInterfaceId},
		{"network_interface", item.NetworkInterfaceOwnerId}, {"private_ip", item.PrivateIpAddress},
	} {
		if field.value == nil {
			continue
		}
		if strings.TrimSpace(*field.value) == "" {
			a.Associations = nil
			return a
		}
		a.Associations = append(a.Associations, field.name)
	}
	if item.SubnetId != nil && len(a.Associations) == 0 {
		a.Associations = nil
	}
	return a
}
