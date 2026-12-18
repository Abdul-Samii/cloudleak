package report

import "testing"

func TestRounding(t *testing.T) {
	for n, want := range map[int64]string{0: "$0.00", 4999: "$0.00", 5000: "$0.01", 995000: "$1.00", 8450000: "$8.45"} {
		if got := dollars(n); got != want {
			t.Error(n, got)
		}
	}
}
