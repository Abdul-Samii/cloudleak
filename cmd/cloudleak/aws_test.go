package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Abdul-Samii/cloudleak/internal/inventory"
)

func TestLiveCLI(t *testing.T) {
	base := []string{"scan", "--aws", "--profile", "synthetic", "--expect-account", "000000000000", "--region", "eu-west-3"}
	now := func() time.Time { return time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC) }
	forbidden := func(context.Context, inventory.AWSOptions) (inventory.Snapshot, error) {
		t.Fatal("unexpected AWS configuration load")
		return inventory.Snapshot{}, nil
	}
	for _, args := range [][]string{base[:6], append(base, "--rates", demo), append(base, "--endpoint", "invalid"), append(base, "--fixture", example), {"scan", "--fixture", example, "--region", "eu-west-3"}, {"scan", "--aws", "--region", "eu-west-3"}} {
		var out, stderr bytes.Buffer
		if code := execute(t.Context(), args, &out, &stderr, now, forbidden); code != 1 || out.Len() != 0 || stderr.Len() == 0 {
			t.Error(args, code)
		}
	}
	var out, stderr bytes.Buffer
	if code := execute(t.Context(), []string{"scan", "--fixture", example}, &out, &stderr, now, forbidden); code != 0 {
		t.Fatal(code)
	}
	out.Reset()
	fake := func(ctx context.Context, o inventory.AWSOptions) (inventory.Snapshot, error) {
		if _, ok := ctx.Deadline(); !ok || len(o.Regions) != 2 || o.Profile != "synthetic" || o.Account != "000000000000" {
			t.Fatal("incorrect live options")
		}
		return inventory.Snapshot{Source: "live", Regions: []inventory.Region{
			{Name: o.Regions[0], AddressesFailed: true, AddressError: "access_denied", Volumes: []inventory.Volume{
				{ID: "vol-00000001", Size: 10, Type: "gp3", State: "available", Attachments: []string{}},
			}},
			{Name: o.Regions[1]},
		}}, nil
	}
	code := execute(t.Context(), append(base, "--region", "us-east-1", "--format", "json", "--fail-on-candidate"), &out, &stderr, now, fake)
	if code != 2 || stderr.Len() == 0 {
		t.Fatal(code)
	}
	for _, part := range []string{`"mode":"live"`, `"error_code":"access_denied"`, `"unpriced":1`, `"cost_complete":false`} {
		if !strings.Contains(out.String(), part) {
			t.Fatal(out.String())
		}
	}
	if strings.Contains(out.String(), "000000000000") || strings.Contains(out.String(), "Synthetic snapshot") {
		t.Fatal("incorrect live report metadata")
	}
}
