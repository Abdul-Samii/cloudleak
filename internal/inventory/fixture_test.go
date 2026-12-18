package inventory

import (
	"strings"
	"testing"
)

func TestFixture(t *testing.T) {
	const empty = `{"source":"synthetic","regions":[{"region":"eu-west-3","volumes":[],"addresses":[]}]}`
	if _, err := Decode([]byte(empty)); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", empty + "{}", "{}", strings.Replace(empty, "[]", "null", 1), strings.Replace(empty, "volumes", "Volumes", 1), strings.Replace(empty, "volumes", "other", 1), strings.Replace(empty, "[]", `[{"id":"bad"}]`, 1), strings.Replace(empty, "[]", `[{"id":"vol-00000001"},{"id":"vol-00000001"}]`, 1), strings.Replace(empty, "[]", `[{"id":"vol-00000001","id":"vol-00000002"}]`, 1)} {
		if _, err := Decode([]byte(bad)); err == nil {
			t.Error(bad)
		}
	}
}
