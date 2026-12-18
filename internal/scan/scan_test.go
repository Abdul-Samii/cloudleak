package scan

import (
	"encoding/json"
	"math"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Abdul-Samii/cloudleak/internal/inventory"
)

var fixed = time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)

func read(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("../../examples/" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestRules(t *testing.T) {
	v := inventory.Volume{ID: "vol-00000001", Type: "gp3", Size: 1, State: "available", Attachments: []string{}, Created: fixed}
	for _, tc := range []struct {
		change func(*inventory.Volume)
		want   string
	}{
		{func(v *inventory.Volume) {}, Candidate},
		{func(v *inventory.Volume) { v.Size = 0 }, Unknown},
		{func(v *inventory.Volume) { v.Attachments = nil }, Unknown},
		{func(v *inventory.Volume) { v.Attachments = []string{"instance"} }, Unknown},
		{func(v *inventory.Volume) { v.State = "in-use" }, Unknown},
		{func(v *inventory.Volume) { v.State = "creating" }, Skipped},
		{func(v *inventory.Volume) { v.Tags = map[string]string{"cloudleak:keep": "TrUe"} }, Protected},
		{func(v *inventory.Volume) {
			v.Tags = map[string]string{"CloudLeak:keep": "true", "cloudleak:keep": "false"}
		}, Candidate},
	} {
		x := v
		tc.change(&x)
		if got, _ := volumeRule(x); got != tc.want {
			t.Errorf("%+v: %s", x, got)
		}
	}
	a := inventory.Address{ID: "eipalloc-00000001", Domain: "vpc", Pool: "amazon", Associations: []string{}}
	for _, kind := range []string{"association", "instance", "private_ip", "network_interface"} {
		x := a
		x.Associations = []string{kind}
		if got, _ := addressRule(x); got != Skipped {
			t.Error(kind, got)
		}
	}
	for _, tc := range []struct {
		change func(*inventory.Address)
		want   string
	}{
		{func(a *inventory.Address) {}, Candidate},
		{func(a *inventory.Address) { a.Associations = nil }, Unknown},
		{func(a *inventory.Address) { a.ID = "" }, Unknown},
		{func(a *inventory.Address) { a.Pool = "mystery" }, Unknown},
		{func(a *inventory.Address) { a.CustomerOwned = true }, Skipped},
		{func(a *inventory.Address) { a.Carrier = true }, Skipped},
		{func(a *inventory.Address) { a.Managed = "nlb" }, Skipped},
		{func(a *inventory.Address) { a.Tags = map[string]string{"cloudleak:keep": "TRUE"} }, Protected},
	} {
		x := a
		tc.change(&x)
		if got, _ := addressRule(x); got != tc.want {
			t.Errorf("%+v: %s", x, got)
		}
	}
}

func TestCosts(t *testing.T) {
	v := inventory.Volume{Type: "gp3", Size: 10, Location: "regional", IOPS: 4000, Throughput: 150}
	r := Rates{Storage: Rate{80000, true}, IOPS: Rate{5000, true}, Throughput: Rate{40000, true}}
	check := func(want int64) {
		t.Helper()
		n, _, err := volumeCost(v, r)
		if err != nil || want < 0 && n != nil || want >= 0 && (n == nil || *n != want) {
			t.Fatalf("expected %d, got %v %v", want, n, err)
		}
	}
	check(6800000)
	r.IOPS = Rate{}
	check(-1)
	v.IOPS = 3000
	r.Throughput = Rate{}
	check(-1)
	v.Throughput = 125
	check(800000)
	v.Location = "outpost"
	check(-1)
	v.Location = "regional"
	v.IOPS = 0
	check(-1)
	v.IOPS = 3000
	r.Storage = Rate{0, true}
	check(0)
	r.Storage = Rate{math.MaxInt64, true}
	if _, _, err := volumeCost(v, r); err == nil {
		t.Fatal("product overflow")
	}
	n := int64(math.MaxInt64)
	if add(&n, 1, 1) == nil {
		t.Fatal("sum overflow")
	}
}

func TestPrices(t *testing.T) {
	data := string(read(t, "rates-demo"))
	for _, pair := range [][2]string{{"USD", "EUR"}, {"2026-12-01", "2026-02-30"}, {"2026-12-01", "2027-01-01"}, {"demo", "other"}, {"0.080000", "-1"}, {"0.080000", "1.0000001"}, {"0.080000", "1e4"}, {"0.080000", "9223372036854.775808"}, {`"0.080000"`, `0.08`}, {`"eu-west-3":`, `"eu-west-3": {}, "eu-west-3":`}, {"https://example.invalid", "http://example.invalid"}} {
		if _, err := DecodePrices([]byte(strings.Replace(data, pair[0], pair[1], 1)), fixed); err == nil {
			t.Error(pair)
		}
	}
}

func TestOrderAndPrivacy(t *testing.T) {
	f, err := inventory.Decode(read(t, "inventory"))
	if err != nil {
		t.Fatal(err)
	}
	p, err := DecodePrices(read(t, "rates-demo"), fixed)
	if err != nil {
		t.Fatal(err)
	}
	r := &f.Regions[0]
	r.Volumes[0].Tags = map[string]string{"hidden": "192.0.2.1", "other": "10.0.0.1"}
	f.Regions = append(f.Regions, inventory.Region{Name: "us-east-1", Volumes: r.Volumes[:1]})
	run := func() Report {
		out, err := Run(f, p, fixed)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	out := run()
	if out.Summary.Unpriced != 2 || out.Summary.Total != 8450000 {
		t.Fatal(out.Summary)
	}
	// Keep the second region independent of the first region's ordering.
	f.Regions[1].Volumes = slices.Clone(f.Regions[1].Volumes)
	slices.Reverse(f.Regions[0].Volumes)
	slices.Reverse(f.Regions[0].Addresses)
	slices.Reverse(f.Regions)
	if !reflect.DeepEqual(out, run()) {
		t.Fatal("unstable report")
	}
	b, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"hidden", "192.0.2.1", "10.0.0.1"} {
		if strings.Contains(string(b), secret) {
			t.Error("leaked tag")
		}
	}
}

func TestProtectedAddressAndRoundingInputs(t *testing.T) {
	f, err := inventory.Decode(read(t, "inventory"))
	if err != nil {
		t.Fatal(err)
	}
	p, err := DecodePrices(read(t, "rates-demo"), fixed)
	if err != nil {
		t.Fatal(err)
	}
	r := &f.Regions[0]
	r.Addresses = r.Addresses[:1]
	r.Addresses[0].Tags = map[string]string{"cloudleak:keep": "TRUE"}
	r.Volumes = r.Volumes[:2]
	rates := p.Regions[r.Name]
	rates.Storage = Rate{100, true}
	p.Regions[r.Name] = rates
	out, err := Run(f, p, fixed.AddDate(0, 4, 0))
	if err != nil {
		t.Fatal(err)
	}
	if out.Summary.Total != 6000 || out.Summary.Candidates != 2 || out.Summary.Protected != 1 || out.Warning == "" {
		t.Fatal(out)
	}
}
