// Package tests checks the public CLI contract through the compiled binary.
package tests

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestFixtureCLI(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "cloudleak")
	build := exec.Command("go", "build", "-o", bin, "../cmd/cloudleak")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, output)
	}
	const fixture = "../examples/inventory.json"
	const rates = "../examples/rates-demo.json"
	input, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	partial := filepath.Join(dir, "partial.json")
	data := bytes.Replace(input, []byte(`"addresses":`), []byte(`"addresses_failed":true,"addresses":`), 1)
	if err := os.WriteFile(partial, data, 0600); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name, path string
		gate       bool
		code       int
	}{
		{"complete", fixture, false, 0},
		{"invalid", rates, false, 1},
		{"partial_before_gate", partial, true, 2},
		{"candidate_gate", fixture, true, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := []string{"scan", "--fixture", tc.path, "--rates", rates, "--format", "json"}
			if tc.gate {
				args = append(args, "--fail-on-candidate")
			}
			cmd := exec.CommandContext(t.Context(), bin, args...)
			cmd.Env = []string{"AWS_EC2_METADATA_DISABLED=true"}
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			out, err := cmd.Output()
			if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != tc.code {
				t.Fatalf("want exit %d, got %v: %s", tc.code, err, stderr.String())
			}
			t.Logf("exit %d", tc.code)
			if (tc.code == 1 || tc.code == 2) != (stderr.Len() > 0) {
				t.Fatalf("unexpected stderr: %q", stderr.String())
			}
			if tc.code == 1 {
				if len(out) != 0 {
					t.Fatal("invalid input produced a report")
				}
				return
			}
			var report struct {
				Mode     string         `json:"mode"`
				Complete bool           `json:"complete"`
				Summary  map[string]any `json:"summary"`
				Findings []struct {
					Status string `json:"status"`
					Cost   *int64 `json:"monthly_micro_usd"`
				} `json:"findings"`
			}
			if err := json.Unmarshal(out, &report); err != nil {
				t.Fatal(err)
			}
			if report.Mode != "fixture" || report.Complete != (tc.code != 2) {
				t.Fatal("wrong scan mode or coverage")
			}
			if tc.code == 2 && !strings.Contains(string(out), "fixture_partial") {
				t.Fatal("missing failure evidence")
			}
			for key, want := range map[string]int{"scanned": 14, "candidates": 4, "protected": 1, "unknown": 3, "skipped": 6, "priced": 3, "unpriced": 1, "known_actionable_micro_usd": 8450000} {
				if got := report.Summary[key]; got != float64(want) {
					t.Errorf("%s: got %v, want %d", key, got, want)
				}
			}
			if report.Summary["cost_complete"] != false {
				t.Error("unpriced candidate must leave pricing incomplete")
			}
			var protected, unpriced int
			for _, f := range report.Findings {
				if f.Status == "PROTECTED" && f.Cost != nil && *f.Cost == 1600000 {
					protected++
				}
				if f.Status == "CANDIDATE" && f.Cost == nil {
					unpriced++
				}
			}
			if protected != 1 || unpriced != 1 {
				t.Error("expected one protected $1.60 estimate and one unpriced candidate")
			}
		})
	}
}
