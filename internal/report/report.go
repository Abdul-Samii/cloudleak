package report

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/Abdul-Samii/cloudleak/internal/scan"
)

// Round half up only for display, after summing exact micro-USD.
func dollars(n int64) string {
	cents := n / 10000
	if n%10000 >= 5000 {
		cents++
	}
	return fmt.Sprintf("$%d.%02d", cents/100, cents%100)
}

func coverage(ok bool) string {
	if ok {
		return "complete"
	}
	return "INCOMPLETE"
}

func Write(w io.Writer, r scan.Report, format string) error {
	if format == "json" {
		return json.NewEncoder(w).Encode(r)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "CloudLeak | %s | inventory %s | candidate pricing %s\n", r.Mode, coverage(r.Complete), coverage(r.Summary.CostComplete))
	if r.Prices.Mode != "" {
		fmt.Fprintf(&b, "Rates: %s USD, %s, %s\n", r.Prices.Mode, r.Prices.AsOf, r.Prices.Source)
	}
	if r.Warning != "" {
		fmt.Fprintln(&b, r.Warning)
	}
	for _, c := range r.Coverage {
		fmt.Fprintf(&b, "%s %s: %d scanned, %s %s\n", c.Region, c.Rule, c.Scanned, coverage(c.Complete), c.Error)
	}
	t := tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
	fmt.Fprintln(t, "REGION\tRULE\tID\tSTATUS\tUSD/MONTH\tEVIDENCE")
	for _, f := range r.Findings {
		cost := "UNKNOWN"
		if f.Cost != nil {
			cost = dollars(*f.Cost)
		}
		id := f.ID
		if id == "" {
			id = "(missing)"
		}
		note := f.Evidence
		if f.Cost == nil && f.Status != scan.Unknown {
			note += " (" + f.Formula + ")"
		}
		fmt.Fprintf(t, "%s\t%s\t%s\t%s\t%s\t%s\n", f.Region, f.Rule, id, f.Status, cost, note)
	}
	if err := t.Flush(); err != nil {
		return err
	}
	s := r.Summary
	fmt.Fprintf(&b, "Scanned %d | candidates %d | priced %d | unpriced %d | protected %d | unknown %d | skipped %d\n", s.Scanned, s.Candidates, s.Priced, s.Unpriced, s.Protected, s.Unknown, s.Skipped)
	fmt.Fprintf(&b, "Known actionable total: %s/month (excludes protected and unpriced)\n", dollars(s.Total))
	if s.Candidates > 0 {
		fmt.Fprintln(&b, "For each candidate:", scan.Review)
	}
	fmt.Fprintln(&b, r.Caveats)
	_, err := io.WriteString(w, b.String())
	return err
}
