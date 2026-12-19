package main

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/Abdul-Samii/cloudleak/internal/inventory"
	"github.com/Abdul-Samii/cloudleak/internal/scan"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const example = "../../examples/inventory.json"
const demo = "../../examples/rates-demo.json"

func invoke(t *testing.T, code int, args ...string) string {
	t.Helper()
	var out, stderr bytes.Buffer
	got := run(args, &out, &stderr, func() time.Time { return time.Date(2026, 12, 16, 13, 0, 0, 0, time.FixedZone("CET", 3600)) })
	if got != code || (code == 1 || code == 2) != (stderr.Len() > 0) || code == 1 && out.Len() != 0 {
		t.Fatalf("%v: exit %d, stdout %q stderr %q", args, got, out.String(), stderr.String())
	}
	return out.String()
}

func TestExample(t *testing.T) {
	base := []string{"scan", "--fixture", example, "--rates", demo}
	table := invoke(t, 0, base...)
	for _, part := range []string{"inventory complete", "candidate pricing INCOMPLETE", "$8.45/month", "$1.60", "Scanned 14 | candidates 4 | priced 3 | unpriced 1 | protected 1 | unknown 3 | skipped 6"} {
		if !strings.Contains(table, part) {
			t.Fatal(table)
		}
	}
	if invoke(t, 3, append(base, "--fail-on-candidate")...) != table {
		t.Fatal("gate changed report")
	}
	raw := invoke(t, 0, append(base, "--format", "json")...)
	var r scan.Report
	if err := json.Unmarshal([]byte(raw), &r); err != nil {
		t.Fatal(err)
	}
	want := scan.Summary{Scanned: 14, Candidates: 4, Protected: 1, Unknown: 3, Skipped: 6, Priced: 3, Unpriced: 1, Total: 8450000}
	if r.Summary != want || !r.Complete || r.Version != 1 || r.Mode != "fixture" || r.Hours != 730 || r.Prices.Mode != "demo" || r.Prices.Source == "" || len(r.Coverage) != 2 || r.Generated.Format(time.RFC3339) != "2026-12-16T12:00:00Z" {
		t.Fatal(raw)
	}
	ids := []string{"vol-00000001", "vol-00000002", "vol-00000003", "vol-00000005", "vol-00000006", "vol-00000008", "eipalloc-00000001", "eipalloc-00000005"}
	amounts := []int64{800000, 4000000, 1600000, -1, -1, -1, 3650000, -1}
	statuses := strings.Fields("CANDIDATE CANDIDATE PROTECTED CANDIDATE UNKNOWN UNKNOWN CANDIDATE UNKNOWN")
	if len(r.Findings) != len(ids) {
		t.Fatal(raw)
	}
	for i, f := range r.Findings {
		n := int64(-1)
		if f.Cost != nil {
			n = *f.Cost
		}
		if f.ID != ids[i] || f.Status != statuses[i] || n != amounts[i] || f.Evidence == "" || f.Formula == "" || f.Status == "CANDIDATE" && f.Recommendation == "" {
			t.Error(f)
		}
	}
}

func TestCLI(t *testing.T) {
	invoke(t, 0, "--help")
	invoke(t, 0, "scan", "--help")
	invoke(t, 0, "--version")
	for _, args := range [][]string{{"scan"}, {"scan", "--fixture", demo}, {"scan", "--fixture", example, "--rates", example}, {"scan", "--aws", "--rates", demo}, {"scan", "--fixture", example, "--aws"}, {"scan", "--fixture", example, "--timeout", "0s"}, {"scan", "--fixture", example, "--format", "xml"}, {"scan", "--fixture", example, "--rates="}, {"scan", "--fixture", example, "--fixture", example}} {
		invoke(t, 1, args...)
	}
	if !strings.Contains(invoke(t, 0, "scan", "--fixture", example), "unpriced 4") {
		t.Fatal("missing rates")
	}
	path := filepath.Join(t.TempDir(), "fixture.json")
	write := func(data string) {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(`{"source":"synthetic","regions":[{"region":"eu-west-3","volumes":[],"addresses":[]}]}`)
	invoke(t, 0, "scan", "--fixture", path, "--fail-on-candidate")
	b, err := os.ReadFile(example)
	if err != nil {
		t.Fatal(err)
	}
	write(strings.Replace(string(b), `"volumes":`, `"volumes_failed":true,"volumes":`, 1))
	raw := invoke(t, 2, "scan", "--fixture", path, "--format", "json", "--fail-on-candidate")
	if !strings.Contains(raw, `"complete":false`) || !strings.Contains(raw, "fixture_partial") {
		t.Fatal(raw)
	}
}

func run(args []string, out, stderr io.Writer, now func() time.Time) int {
	return execute(context.Background(), args, out, stderr, now, inventory.Live)
}
