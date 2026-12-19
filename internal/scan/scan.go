package scan

import (
	"cmp"
	"slices"
	"time"

	"github.com/Abdul-Samii/cloudleak/internal/inventory"
)

type Coverage struct {
	Region   string `json:"region"`
	Rule     string `json:"rule"`
	Complete bool   `json:"complete"`
	Scanned  int    `json:"scanned"`
	Error    string `json:"error_code,omitempty"`
}

type Finding struct {
	Region         string `json:"region"`
	Rule           string `json:"rule"`
	ID             string `json:"id"`
	Status         string `json:"status"`
	Evidence       string `json:"evidence"`
	Cost           *int64 `json:"monthly_micro_usd"`
	Formula        string `json:"pricing_detail"`
	Recommendation string `json:"recommendation,omitempty"`
}

type Summary struct {
	Scanned      int   `json:"scanned"`
	Candidates   int   `json:"candidates"`
	Protected    int   `json:"protected"`
	Unknown      int   `json:"unknown"`
	Skipped      int   `json:"skipped"`
	Priced       int   `json:"priced"`
	Unpriced     int   `json:"unpriced"`
	Total        int64 `json:"known_actionable_micro_usd"`
	CostComplete bool  `json:"cost_complete"`
}

type Report struct {
	Version   int        `json:"schema_version"`
	Generated time.Time  `json:"generated_at"`
	Mode      string     `json:"mode"`
	Regions   []string   `json:"regions"`
	Complete  bool       `json:"complete"`
	Coverage  []Coverage `json:"coverage"`
	Summary   Summary    `json:"summary"`
	Findings  []Finding  `json:"findings"`
	Prices    Prices     `json:"pricing"`
	Hours     int        `json:"month_hours"`
	Warning   string     `json:"pricing_warning,omitempty"`
	Caveats   string     `json:"caveats"`
}

func (r *Report) cover(region, rule string, count int, failed bool, code string) {
	c := Coverage{Region: region, Rule: rule, Scanned: count, Complete: !failed}
	if failed {
		c.Error = code
		if code == "" {
			c.Error = "fixture_partial"
		}
		r.Complete = false
	}
	r.Summary.Scanned += count
	r.Coverage = append(r.Coverage, c)
}

func (r *Report) record(f Finding, cost func() (*int64, string, error)) error {
	s := &r.Summary
	switch f.Status {
	case Skipped:
		s.Skipped++
		return nil
	case Unknown:
		s.Unknown++
		f.Formula = "insufficient evidence"
	case Candidate, Protected:
		var err error
		f.Cost, f.Formula, err = cost()
		if err != nil {
			return err
		}
		if f.Status == Protected {
			s.Protected++
		} else {
			f.Recommendation = Review
			s.Candidates++
			if f.Cost == nil {
				s.Unpriced++
			} else {
				s.Priced++
				if err := add(&s.Total, 1, *f.Cost); err != nil {
					return err
				}
			}
		}
	}
	r.Findings = append(r.Findings, f)
	return nil
}

func Run(input inventory.Snapshot, p Prices, now time.Time) (Report, error) {
	out := Report{Version: 1, Generated: now.UTC(), Mode: "fixture", Complete: true, Findings: []Finding{}, Prices: p, Hours: MonthHours,
		Caveats: "Synthetic snapshot. Continuous allocation for 730 hours. Excludes taxes, discounts and credits. No measured bills, savings or idle duration."}
	if input.Source == "live" {
		out.Mode = "live"
		out.Caveats = "Point-in-time inventory. Estimates assume continuous allocation for 730 hours and exclude taxes, credits and discounts. No measured bills, savings or idle duration."
	}
	if p.Mode == "" {
		out.Warning = "No rates supplied"
	} else if date, _ := time.Parse(time.DateOnly, p.AsOf); now.After(date.AddDate(0, 0, 90)) {
		out.Warning = "Rates older than 90 days"
	}
	regions := slices.Clone(input.Regions)
	slices.SortFunc(regions, func(a, b inventory.Region) int { return cmp.Compare(a.Name, b.Name) })
	for _, r := range regions {
		out.Regions = append(out.Regions, r.Name)
		out.cover(r.Name, EBS, len(r.Volumes), r.VolumesFailed, r.VolumeError)
		out.cover(r.Name, EIP, len(r.Addresses), r.AddressesFailed, r.AddressError)
		rates := p.Regions[r.Name]
		for _, v := range r.Volumes {
			f := Finding{Region: r.Name, Rule: EBS, ID: v.ID}
			f.Status, f.Evidence = volumeRule(v)
			if err := out.record(f, func() (*int64, string, error) { return volumeCost(v, rates) }); err != nil {
				return Report{}, err
			}
		}
		for _, a := range r.Addresses {
			f := Finding{Region: r.Name, Rule: EIP, ID: a.ID}
			f.Status, f.Evidence = addressRule(a)
			if err := out.record(f, func() (*int64, string, error) { return addressCost(a, rates) }); err != nil {
				return Report{}, err
			}
		}
	}
	slices.SortFunc(out.Findings, func(a, b Finding) int {
		return cmp.Or(cmp.Compare(a.Region, b.Region), cmp.Compare(a.Rule, b.Rule), cmp.Compare(a.ID, b.ID))
	})
	out.Summary.CostComplete = out.Complete && out.Summary.Unpriced == 0
	return out, nil
}
