package scan

import (
	"fmt"
	"strings"

	"github.com/Abdul-Samii/cloudleak/internal/inventory"
)

const (
	Candidate = "CANDIDATE"
	Protected = "PROTECTED"
	Unknown   = "UNKNOWN"
	Skipped   = "SKIPPED"
	EBS       = "EBS_UNATTACHED"
	EIP       = "EIP_UNASSOCIATED"
	Review    = "Review with the owner and check IaC state and retention obligations."
)

func matched(tags map[string]string, evidence string) (string, string) {
	if strings.EqualFold(tags["cloudleak:keep"], "true") {
		return Protected, evidence + "; cloudleak:keep=true"
	}
	return Candidate, evidence
}

func volumeRule(v inventory.Volume) (string, string) {
	if v.Managed {
		return Skipped, "service-managed volume"
	}
	switch v.State {
	case "creating", "deleting", "deleted", "error":
		return Skipped, "non-available state"
	case "in-use":
		if len(v.Attachments) == 0 {
			return Unknown, "in-use without attachment evidence"
		}
		return Skipped, "attached"
	case "available":
		if v.Attachments == nil {
			return Unknown, "missing attachment evidence"
		}
		if len(v.Attachments) > 0 {
			return Unknown, "available with attachment"
		}
		if v.Size <= 0 || v.Type == "" {
			return Unknown, "missing size or volume type"
		}
		return matched(v.Tags, fmt.Sprintf("available, no attachments, %d GiB", v.Size))
	default:
		return Unknown, "missing or unrecognized volume state"
	}
}

func addressRule(a inventory.Address) (string, string) {
	switch {
	case a.ID == "":
		return Unknown, "missing allocation ID"
	case a.Domain != "vpc":
		return Unknown, "unsupported domain"
	case a.Managed != "" || a.CustomerOwned || a.Carrier:
		return Skipped, "managed or excluded ownership"
	case a.Pool == "":
		return Unknown, "missing public pool"
	case strings.HasPrefix(a.Pool, "ipv4pool-ec2-"):
		return Skipped, "non-Amazon pool"
	case a.Pool != "amazon":
		return Unknown, "unknown public pool"
	case a.Associations == nil:
		return Unknown, "missing association evidence"
	}
	for _, kind := range a.Associations {
		switch kind {
		case "association", "instance", "network_interface", "private_ip":
		default:
			return Unknown, "invalid association evidence"
		}
	}
	if len(a.Associations) > 0 {
		return Skipped, "associated"
	}
	return matched(a.Tags, "VPC, Amazon pool, unmanaged, no association")
}
