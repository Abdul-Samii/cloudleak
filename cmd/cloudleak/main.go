package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/Abdul-Samii/cloudleak/internal/inventory"
	"github.com/Abdul-Samii/cloudleak/internal/report"
	"github.com/Abdul-Samii/cloudleak/internal/scan"
)

const help = `CloudLeak — read-only resource review using synthetic fixtures

Usage: cloudleak scan --fixture FILE [--rates FILE] [--format table|json]
                      [--timeout 30s] [--fail-on-candidate]
       cloudleak --help | --version

Omit rates for unknown estimates. Live AWS scans are unavailable.
Exit codes: 0 success, 1 invalid input, 2 incomplete scan, 3 candidate gate.`

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, time.Now)) }

func run(args []string, out, stderr io.Writer, now func() time.Time) int {
	fail := func(code int, msg string) int { fmt.Fprintln(stderr, "cloudleak:", msg); return code }
	if len(args) == 0 || len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Fprintln(out, help)
		return 0
	}
	if len(args) == 1 && args[0] == "--version" {
		fmt.Fprintln(out, "cloudleak dev")
		return 0
	}
	if args[0] != "scan" {
		return fail(1, "expected scan; use --help")
	}
	fs := flag.NewFlagSet("scan", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	path := fs.String("fixture", "", "")
	rates := fs.String("rates", "", "")
	format := fs.String("format", "table", "")
	gate := fs.Bool("fail-on-candidate", false, "")
	timeout := fs.Duration("timeout", 30*time.Second, "")
	// Reject repeated options instead of silently using the final value.
	fs.VisitAll(func(f *flag.Flag) { f.Value = &singleOption{Value: f.Value} })
	if err := fs.Parse(args[1:]); err == flag.ErrHelp {
		fmt.Fprintln(out, help)
		return 0
	} else if err != nil || fs.NArg() != 0 || *path == "" || *timeout <= 0 || (*format != "table" && *format != "json") {
		return fail(1, "invalid scan arguments; use --help")
	}
	type result struct {
		r   scan.Report
		err error
	}
	done := make(chan result, 1)
	timer := time.NewTimer(*timeout)
	defer timer.Stop()
	go func() { r, err := load(*path, *rates, now()); done <- result{r, err} }()
	select {
	case <-timer.C:
		return fail(2, "fixture scan timed out")
	case res := <-done:
		if res.err != nil {
			return fail(1, res.err.Error())
		}
		if err := report.Write(out, res.r, *format); err != nil {
			return fail(2, "report write failed")
		}
		if !res.r.Complete {
			return fail(2, "incomplete inventory")
		}
		if *gate && res.r.Summary.Candidates > 0 {
			return 3
		}
		return 0
	}
}

func load(path, rates string, now time.Time) (scan.Report, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return scan.Report{}, errors.New("cannot read fixture")
	}
	input, err := inventory.Decode(data)
	if err != nil {
		return scan.Report{}, fmt.Errorf("fixture: %w", err)
	}
	var p scan.Prices
	if rates != "" {
		data, err = os.ReadFile(rates)
		if err != nil {
			return scan.Report{}, errors.New("cannot read rates")
		}
		p, err = scan.DecodePrices(data, now)
		if err != nil {
			return scan.Report{}, fmt.Errorf("rates: %w", err)
		}
	}
	return scan.Run(input, p, now)
}

type singleOption struct {
	flag.Value
	set bool
}

func (o *singleOption) IsBoolFlag() bool {
	b, ok := o.Value.(interface{ IsBoolFlag() bool })
	return ok && b.IsBoolFlag()
}

func (o *singleOption) Set(value string) error {
	if o.set || value == "" {
		return errors.New("empty or repeated flag")
	}
	o.set = true
	return o.Value.Set(value)
}
