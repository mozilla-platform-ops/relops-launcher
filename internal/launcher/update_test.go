package launcher

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mozilla-platform-ops/relops-launcher/internal/selfupdate"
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

func TestBackgroundUpdateCommandEligibility(t *testing.T) {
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
		{args: []string{"repo", "tools"}, refresh: true},
		{args: []string{"repo", "--offline", "tools"}},
		{args: []string{"repo", "--help"}},
		{args: []string{"update", "--check"}},
		{args: []string{"run", "--help"}},
		{args: []string{"--version"}},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			o, done, err := parse(tc.args, io.Discard, "1.0.0")
			if got := o.startsBackgroundUpdates(done, err); got != tc.refresh || (err != nil) != tc.invalid {
				t.Fatalf("refresh=%t, error=%v", got, err)
			}
		})
	}
}

func TestBackgroundUpdatesDisabled(t *testing.T) {
	t.Setenv("CI", "")
	t.Setenv("RELOPS_NO_AUTO_UPDATE", "")
	if !backgroundUpdatesAllowed() {
		t.Fatal("background updates disabled by default")
	}
	t.Setenv("CI", "true")
	if backgroundUpdatesAllowed() {
		t.Fatal("background updates enabled in CI")
	}
	t.Setenv("CI", "")
	t.Setenv("RELOPS_NO_AUTO_UPDATE", "1")
	if backgroundUpdatesAllowed() {
		t.Fatal("background updates ignored the opt-out")
	}
}

func TestAutomaticUpdateMarkerFollowsSymlink(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "relops")
	if err := os.WriteFile(target, nil, 0755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "shortcut")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if got := autoUpdateDestination(link); got != target {
		t.Fatalf("update target = %q, want %q", got, target)
	}
	if err := os.WriteFile(target+selfupdate.AutomaticOptOutSuffix, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if got := autoUpdateDestination(link); got != "" {
		t.Fatalf("managed installation at %q can still auto-update", got)
	}
}
