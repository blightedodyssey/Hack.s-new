package agents

import (
	"slices"
	"strings"
	"testing"

	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/theme"
)

func TestEveryAgentIsComplete(t *testing.T) {
	seen := map[string]bool{}
	for _, a := range All {
		if a.Key == "" || a.Name == "" || a.Command == "" || a.Missing == "" || a.Args == nil {
			t.Errorf("%q misses something: %+v", a.Key, a)
		}
		if a.Key != strings.ToLower(a.Key) || strings.ContainsAny(a.Key, " /.") {
			t.Errorf("%q becomes a file name and a settings name, so keep it simple", a.Key)
		}
		if seen[a.Key] || seen[a.Command] {
			t.Errorf("%q is there twice", a.Key)
		}
		seen[a.Key], seen[a.Command] = true, true
		if a.Start != nil && (a.Login == nil || a.Status == nil) {
			t.Errorf("%s has a built-in view, so harness must be able to open its sign-in and check it", a.Name)
		}
		if _, ok := theme.Warm().Panes[a.Key]; !ok {
			t.Errorf("%s has no look of its own in internal/theme", a.Name)
		}
	}
}

// The person's account depends on this one.
func TestAntigravityIsNeverDriven(t *testing.T) {
	a, ok := Find("agy")
	if !ok {
		t.Fatal("Antigravity is gone")
	}
	if a.Start != nil || a.Login != nil || a.Logout != nil || a.Status != nil || a.NewID != nil {
		t.Error("harness can run Antigravity by itself")
	}
	for _, used := range []bool{false, true} {
		for _, m := range []provider.Mode{"", provider.Ask, provider.Auto} {
			got := a.Args(CLI{Resume: "id", New: "id", Model: "m", Mode: m, Used: used})
			if len(got) > 0 && !slices.Equal(got, []string{"--continue"}) {
				t.Errorf("Antigravity gets %q", got)
			}
		}
	}
}

func TestTheModeIsAlwaysSaid(t *testing.T) {
	for _, a := range All {
		if a.Start == nil {
			continue
		}
		for _, c := range []CLI{{}, {Used: true}, {Resume: "id"}, {New: "id"}, {Model: "m"}} {
			for m, bad := range map[provider.Mode]string{provider.Ask: "auto", provider.Auto: "default"} {
				c.Mode = m
				got := strings.Join(a.Args(c), " ")
				if !strings.Contains(got, "--permission-mode ") && !strings.Contains(got, "approvals_reviewer=") {
					t.Errorf("%s: %q leaves the mode to the tool's own settings", a.Name, got)
				}
				if strings.Contains(got, "--permission-mode "+bad) || strings.Contains(got, "bypass") || strings.Contains(got, "danger") || strings.Contains(got, "never") {
					t.Errorf("%s in %s mode: %q", a.Name, m, got)
				}
			}
		}
	}
}
