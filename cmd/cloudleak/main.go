package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"time"

	"github.com/Abdul-Samii/cloudleak/internal/inventory"
	"github.com/Abdul-Samii/cloudleak/internal/report"
	"github.com/Abdul-Samii/cloudleak/internal/scan"
)

const help = `CloudLeak — read-only AWS resource review

Usage: cloudleak scan --fixture FILE [--rates FILE] [--format table|json]
                      [--timeout 30s] [--fail-on-candidate]
       cloudleak scan --aws --profile NAME --region REGION --expect-account ID
                      [--region REGION ...] [--rates FILE] [--format table|json]
                      [--timeout 30s] [--fail-on-candidate]
       cloudleak --help | --version

Omit rates for unknown estimates. AWS mode accepts resolved profile credentials or a named SSO session.
For SSO, first run aws sso login --profile NAME.
Only verified-list-price rates are accepted in AWS mode.
Exit codes: 0 success, 1 invalid input, 2 incomplete scan, 3 candidate gate.`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := execute(ctx, os.Args[1:], os.Stdout, os.Stderr, time.Now, inventory.Live)
	stop()
	os.Exit(code)
}

type liveSource func(context.Context, inventory.AWSOptions) (inventory.Snapshot, error)

func execute(parent context.Context, args []string, out, stderr io.Writer, now func() time.Time, live liveSource) int {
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
	var opts inventory.AWSOptions
	awsMode := fs.Bool("aws", false, "")
	fs.StringVar(&opts.Profile, "profile", "", "")
	fs.StringVar(&opts.Account, "expect-account", "", "")
	fs.Func("region", "", func(s string) error {
		if !inventory.RegionName.MatchString(s) {
			return errors.New("invalid region")
		}
		opts.Regions = append(opts.Regions, s)
		return nil
	})
	path := fs.String("fixture", "", "")
	rates := fs.String("rates", "", "")
	format := fs.String("format", "table", "")
	gate := fs.Bool("fail-on-candidate", false, "")
	timeout := fs.Duration("timeout", 30*time.Second, "")
	// Reject repeated options instead of silently using the final value.
	fs.VisitAll(func(f *flag.Flag) {
		if f.Name != "region" {
			f.Value = &singleOption{Value: f.Value}
		}
	})
	if err := fs.Parse(args[1:]); err == flag.ErrHelp {
		fmt.Fprintln(out, help)
		return 0
	} else if err != nil || fs.NArg() != 0 || *awsMode == (*path != "") || *timeout <= 0 || (*format != "table" && *format != "json") {
		return fail(1, "invalid scan arguments; use --help")
	}
	awsFlag := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "aws" {
			awsFlag = true
		}
	})
	if *awsMode {
		if opts.Profile == "" || opts.Account == "" || len(opts.Regions) == 0 {
			return fail(1, "AWS mode requires --profile, --region and --expect-account")
		}
	} else if opts.Profile != "" || opts.Account != "" || len(opts.Regions) > 0 || awsFlag {
		return fail(1, "AWS options cannot be used with a fixture")
	}
	ctx, cancel := context.WithTimeout(parent, *timeout)
	defer cancel()
	var prices scan.Prices
	if *rates != "" {
		data, err := readFile(ctx, *rates)
		if err != nil {
			if ctx.Err() != nil {
				return fail(2, "scan cancelled or timed out")
			}
			return fail(1, "cannot read rates")
		}
		prices, err = scan.DecodePrices(data, now())
		if err != nil {
			return fail(1, "invalid rates")
		}
		if *awsMode && prices.Mode != "verified-list-price" {
			return fail(1, "AWS mode requires verified list prices or no rate file")
		}
	}
	var input inventory.Snapshot
	var err error
	if *awsMode {
		input, err = live(ctx, opts)
	} else {
		input, err = fixture(ctx, *path)
	}
	if err != nil {
		if errors.Is(err, inventory.ErrIdentity) || ctx.Err() != nil {
			return fail(2, "scan interrupted or identity verification failed")
		}
		return fail(1, err.Error())
	}
	r, err := scan.Run(input, prices, now())
	if err != nil {
		return fail(1, err.Error())
	}
	if ctx.Err() != nil && r.Complete {
		return fail(2, "scan cancelled or timed out")
	}
	if err := report.Write(out, r, *format); err != nil {
		return fail(2, "report write failed")
	}
	if !r.Complete {
		return fail(2, "incomplete inventory")
	}
	if *gate && r.Summary.Candidates > 0 {
		return 3
	}
	return 0
}

func fixture(ctx context.Context, path string) (inventory.Snapshot, error) {
	data, err := readFile(ctx, path)
	if err != nil {
		return inventory.Snapshot{}, errors.New("cannot read fixture")
	}
	return inventory.Decode(data)
}

func readFile(ctx context.Context, path string) ([]byte, error) {
	type result struct {
		data []byte
		err  error
	}
	done := make(chan result, 1)
	go func() {
		data, err := os.ReadFile(path)
		done <- result{data, err}
	}()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case res := <-done:
		return res.data, res.err
	}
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
