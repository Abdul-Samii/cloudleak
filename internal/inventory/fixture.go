package inventory

import (
	"errors"
	"regexp"
	"time"

	"github.com/Abdul-Samii/cloudleak/internal/strictjson"
)

type Snapshot struct {
	Source  string   `json:"source"`
	Regions []Region `json:"regions"`
}

type Region struct {
	VolumeError, AddressError string    `json:"-"`
	Name                      string    `json:"region"`
	Volumes                   []Volume  `json:"volumes"`
	Addresses                 []Address `json:"addresses"`
	VolumesFailed             bool      `json:"volumes_failed"`
	AddressesFailed           bool      `json:"addresses_failed"`
}

type Volume struct {
	Managed     bool              `json:"-"`
	ID          string            `json:"id"`
	State       string            `json:"state"`
	Attachments []string          `json:"attachments"`
	Size        int64             `json:"size_gib"`
	Type        string            `json:"volume_type"`
	IOPS        int64             `json:"iops"`
	Throughput  int64             `json:"throughput_mib_s"`
	Location    string            `json:"location"`
	Tags        map[string]string `json:"tags,omitempty"`
	Created     time.Time         `json:"created_at,omitempty"`
}

type Address struct {
	ID            string            `json:"allocation_id"`
	Domain        string            `json:"domain"`
	Pool          string            `json:"public_ipv4_pool"`
	Managed       string            `json:"service_managed,omitempty"`
	Associations  []string          `json:"associations"`
	CustomerOwned bool              `json:"customer_owned,omitempty"`
	Carrier       bool              `json:"carrier,omitempty"`
	Location      string            `json:"location"`
	Tags          map[string]string `json:"tags,omitempty"`
}

var RegionName = regexp.MustCompile("^[a-z]{2}(-[a-z]+)+-[1-9][0-9]?$")
var volumeID = regexp.MustCompile("^vol-([a-f0-9]{8}|[a-f0-9]{17})$")
var addressID = regexp.MustCompile("^eipalloc-([a-f0-9]{8}|[a-f0-9]{17})$")

func Decode(data []byte) (Snapshot, error) {
	var f Snapshot
	if err := strictjson.Decode(data, &f); err != nil {
		return Snapshot{}, err
	}
	bad := errors.New("invalid fixture: require synthetic source, unique regions, both inventories and unique valid IDs")
	if f.Source != "synthetic" || len(f.Regions) == 0 {
		return Snapshot{}, bad
	}
	regions := map[string]bool{}
	for _, r := range f.Regions {
		if !RegionName.MatchString(r.Name) || regions[r.Name] || r.Volumes == nil || r.Addresses == nil {
			return Snapshot{}, bad
		}
		regions[r.Name] = true
		seen := map[string]bool{}
		for _, v := range r.Volumes {
			if !volumeID.MatchString(v.ID) || seen[v.ID] || v.Size < 0 || v.IOPS < 0 || v.Throughput < 0 {
				return Snapshot{}, bad
			}
			seen[v.ID] = true
		}
		for _, a := range r.Addresses {
			if a.ID == "" {
				continue
			} // Missing allocation identity is an unknown finding.
			if !addressID.MatchString(a.ID) || seen[a.ID] {
				return Snapshot{}, bad
			}
			seen[a.ID] = true
		}
	}
	return f, nil
}
