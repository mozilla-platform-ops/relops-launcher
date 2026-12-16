package launcher

import (
	"bytes"
	"io"
	"strings"
	"testing"
)

func TestUpdateArguments(t *testing.T) {
	for _, tc := range []struct {
		args             []string
		bad, check, done bool
	}{{[]string{"update"}, false, false, false}, {[]string{"update", "--check"}, false, true, false}, {[]string{"update", "--help"}, false, false, true}, {[]string{"update", "--offline"}, true, false, false}, {[]string{"--owner", "other", "update"}, true, false, false}, {[]string{"update", "--check", "extra"}, true, false, false}} {
		var out bytes.Buffer
		o, done, e := parse(tc.args, &out, "1.0.0")
		if (e != nil) != tc.bad || done != tc.done || o.updateCheck != tc.check {
			t.Fatalf("%v: %+v %v %v", tc.args, o, done, e)
		}
	}
}

func TestCatalogRefreshCommandEligibility(t *testing.T) {
	for _, tc := range []struct {
		args             []string
		refresh, invalid bool
	}{
		{args: []string{"run"}, refresh: true},
		{args: []string{"run", "fr"}, refresh: true},
		{args: []string{"run", "unknown-catalog-tool"}, refresh: true, invalid: true},
		{args: []string{"info", "fr"}, refresh: true},
		{args: []string{"catalog", "list"}, refresh: true},
		{args: []string{"catalog", "info", "fr"}, refresh: true},
		{args: []string{"run", "--offline", "fr"}},
		{args: []string{"--offline", "catalog"}},
		{args: []string{"--offline", "info", "fr"}},
		{args: []string{"repo", "tools"}},
		{args: []string{"update", "--check"}},
		{args: []string{"run", "--help"}},
		{args: []string{"--version"}},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			o, _, err := parse(tc.args, io.Discard, "1.0.0")
			if got := o.catalogLookup && !o.offline; got != tc.refresh || (err != nil) != tc.invalid {
				t.Fatalf("refresh=%t, error=%v", got, err)
			}
		})
	}
}
