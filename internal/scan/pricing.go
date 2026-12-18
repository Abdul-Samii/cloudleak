package scan

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Abdul-Samii/cloudleak/internal/inventory"
	"github.com/Abdul-Samii/cloudleak/internal/strictjson"
)

const MonthHours = 730

type Rate struct {
	Micros  int64
	Present bool
}

var decimal = regexp.MustCompile("^[0-9]+([.][0-9]{1,6})?$")

func (r *Rate) UnmarshalJSON(data []byte) error {
	var s string
	if json.Unmarshal(data, &s) != nil || !decimal.MatchString(s) {
		return errors.New("invalid decimal rate")
	}
	whole, frac, _ := strings.Cut(s, ".")
	n, err := strconv.ParseInt(whole+frac+strings.Repeat("0", 6-len(frac)), 10, 64)
	if err != nil {
		return err
	}
	*r = Rate{n, true}
	return nil
}

type Rates struct {
	Storage    Rate `json:"gp3_gib_month"`
	IOPS       Rate `json:"gp3_iops_month"`
	Throughput Rate `json:"gp3_mib_s_month"`
	Address    Rate `json:"eip_hour"`
}

type Prices struct {
	Version  int              `json:"schema_version"`
	Mode     string           `json:"mode"`
	Currency string           `json:"currency"`
	AsOf     string           `json:"as_of"`
	Source   string           `json:"source"`
	Regions  map[string]Rates `json:"regions"`
}

var sourceURL = regexp.MustCompile(`^https://(example[.]invalid|aws[.]amazon[.]com|docs[.]aws[.]amazon[.]com)/[a-zA-Z/_-]+$`)

func DecodePrices(data []byte, now time.Time) (Prices, error) {
	var p Prices
	if err := strictjson.Decode(data, &p); err != nil {
		return Prices{}, err
	}
	date, err := time.Parse(time.DateOnly, p.AsOf)
	bad := errors.New("invalid rate metadata, date, source or region")
	if p.Version != 1 || p.Currency != "USD" || err != nil || date.After(now.UTC()) || len(p.Regions) == 0 || !sourceURL.MatchString(p.Source) {
		return Prices{}, bad
	}
	if p.Mode != "demo" && p.Mode != "verified-list-price" || (p.Mode == "demo") != strings.HasPrefix(p.Source, "https://example.invalid/") {
		return Prices{}, bad
	}
	for name := range p.Regions {
		if !inventory.RegionName.MatchString(name) {
			return Prices{}, bad
		}
	}
	return p, nil
}

var overflow = errors.New("monthly estimate exceeds micro-USD range")

func add(total *int64, qty, rate int64) error {
	if qty < 0 || rate < 0 || qty != 0 && rate > (math.MaxInt64-*total)/qty {
		return overflow
	}
	*total += qty * rate
	return nil
}

func volumeCost(v inventory.Volume, r Rates) (*int64, string, error) {
	if v.Type != "gp3" || v.Location != "regional" {
		return nil, "unsupported type or location", nil
	}
	if v.IOPS < 3000 || v.Throughput < 125 {
		return nil, "missing or inconsistent performance data", nil
	}
	var total int64
	var terms []string
	for _, term := range []struct {
		qty  int64
		unit string
		rate Rate
	}{
		{v.Size, "GiB", r.Storage},
		{max(0, v.IOPS-3000), "extra IOPS", r.IOPS},
		{max(0, v.Throughput-125), "extra MiB/s", r.Throughput},
	} {
		if term.qty == 0 {
			continue
		}
		if !term.rate.Present {
			return nil, "missing " + term.unit + " rate", nil
		}
		if err := add(&total, term.qty, term.rate.Micros); err != nil {
			return nil, "", err
		}
		terms = append(terms, fmt.Sprintf("%d %s x %d micro-USD", term.qty, term.unit, term.rate.Micros))
	}
	return &total, strings.Join(terms, " + "), nil
}

func addressCost(a inventory.Address, r Rates) (*int64, string, error) {
	if a.Location != "regional" || !r.Address.Present {
		return nil, "unsupported location or missing hourly rate", nil
	}
	var total int64
	if err := add(&total, MonthHours, r.Address.Micros); err != nil {
		return nil, "", err
	}
	return &total, fmt.Sprintf("%d hours x %d micro-USD", MonthHours, r.Address.Micros), nil
}

func (r Rate) MarshalJSON() ([]byte, error) {
	if !r.Present {
		return []byte("null"), nil
	}
	return json.Marshal(fmt.Sprintf("%d.%06d", r.Micros/1000000, r.Micros%1000000))
}
