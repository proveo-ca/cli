//go:build e2e && !windows

// SPEC: _spec/cmd/proveo/run-session.puml
package e2e

import (
	"strings"
	"testing"

	"github.com/proveo-ca/proveo/internal/schedule"
)

func TestOpenCodeTmuxPassthroughIsWindowLocal(t *testing.T) {
	requireTmux(t)
	run := dashboardTmux(t)
	control := schedule.NewTmux("control", run)
	if err := control.Start(80, 24, "cat"); err != nil {
		t.Fatal(err)
	}
	option := func(name string) (string, error) {
		out, err := run("show-options", "-wAv", "-t", name, "allow-passthrough")
		return strings.TrimSpace(out), err
	}
	if got, err := option(control.Name); err != nil {
		if strings.Contains(got, "invalid option") || strings.Contains(got, "unknown option") {
			t.Skipf("tmux does not support allow-passthrough: %s", got)
		}
		t.Fatalf("read tmux control window: %s: %v", got, err)
	} else if got != "off" {
		t.Fatalf("fresh tmux server allow-passthrough = %q, want off", got)
	}

	for _, tc := range []struct{ target, want string }{
		{target: "opencode", want: "on"},
		{target: "opencode-browser", want: "on"},
		{target: "codex", want: "off"},
	} {
		sess := schedule.NewTmux(tc.target, run)
		if err := sess.StartAgent(tc.target, 80, 24, "cat"); err != nil {
			t.Fatal(err)
		}
		if got, err := option(sess.Name); err != nil || got != tc.want {
			t.Errorf("%s allow-passthrough = %q (%v), want %q", tc.target, got, err, tc.want)
		}
	}
	if got, err := option(control.Name); err != nil || got != "off" {
		t.Errorf("control window allow-passthrough = %q (%v), want off", got, err)
	}
}
