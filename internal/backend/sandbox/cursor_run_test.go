//go:build !windows

// SPEC: _spec/_plans/cursor-continuity-and-startup-diagnostics.puml
package sandbox

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/proveo-ca/proveo/internal/sbx"
)

func TestCursorCreateFailureRecordsPhaseAndStatus(t *testing.T) {
	for _, tc := range []struct{ name, output, phase string }{
		{"create failed", "error: create refused fixture-secret", stepCreate},
		{"seed failed", "error: startup hook /usr/local/bin/proveo-seed failed fixture-secret", "seed"},
		{"nonfatal seed notice", "proveo-seed: exit 4 — continuing", stepCreate},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bin := t.TempDir()
			script := "#!/bin/sh\ncase \"$1\" in\nversion) echo 'sbx version 0.54.1';;\n*) echo '" +
				tc.output + "' >&2; exit 42;;\nesac\n"
			if err := os.WriteFile(filepath.Join(bin, sbx.Binary), []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			_, log := captured(t)
			err := createSandbox(Input{Image: "proveo/cursor:test", Unattended: true}, sbx.RunConfig{Name: "test-cursor", Agent: sbx.AgentName("cursor")}, nil, os.Environ())
			var exit ExitError
			if !errors.As(err, &exit) || exit.Code != 42 {
				t.Fatalf("create: %v, want exit 42", err)
			}
			want := "cursor run evidence: phase=\"" + tc.phase + "\" exit=42 image=\"proveo/cursor:test\" sbx=0.54.1"
			if got := log.String(); !strings.Contains(got, want) || strings.Contains(got, "fixture-secret") {
				t.Fatalf("log = %q, want %q without raw child output", got, want)
			}
		})
	}
}

func TestNormalCursorEndKeepsNativeHistory(t *testing.T) {
	for _, tc := range []struct {
		name, finalStatus                   string
		inventoryOK, wantStop, wantVerified bool
	}{
		{"inventory unavailable", "", false, false, false},
		{"stopped", "stopped", true, true, true},
		{"still running", "running", true, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := endingSbx(t, ending{row: "sb cursor running"})
			listing(t, tc.inventoryOK)
			listSandboxes = listingFrom(func() ([]sbx.Listed, bool) {
				called, _ := os.ReadFile(calls)
				status := "running"
				if strings.Contains(string(called), "stop sb") {
					status = tc.finalStatus
				}
				return []sbx.Listed{{Name: "sb", ID: "cursor-vm", Status: status}}, tc.inventoryOK
			})
			captureSteps(t)
			screen, _ := captured(t)
			td := endingTeardown(Input{Target: "cursor"}, false)
			td.run(context.Background())
			called, err := os.ReadFile(calls)
			if err != nil {
				t.Fatal(err)
			}
			if !td.keepHome || strings.Contains(screen.String(), "retained for native Cursor resume") != tc.wantVerified ||
				strings.Contains(screen.String(), "stopped state unverified") == tc.wantVerified ||
				strings.Contains(string(called), "stop sb") != tc.wantStop || strings.Contains(string(called), "rm --force") {
				t.Fatalf("teardown: kept=%q\nscreen:\n%s\ncalls:\n%s", td.kept, screen.String(), called)
			}
		})
	}
}

func TestCursorSettingsChangeNeverReplacesTheHistorySandbox(t *testing.T) {
	cfg := sbx.RunConfig{Name: "cursor-existing"}
	_, err := retireIfStale(Input{Target: "cursor"}, cfg, []string{"image"},
		func(string) bool {
			t.Fatal("Cursor should refuse replacement independently of running state")
			return false
		},
		func(Input, sbx.RunConfig, func(string, ...any)) error {
			t.Fatal("Cursor sandbox was replaced")
			return nil
		},
		func(string, ...any) {}, func(string, ...string) {})
	if err == nil || !strings.Contains(err.Error(), cfg.Name) || !strings.Contains(err.Error(), "Cursor history") {
		t.Fatalf("expected a continuity refusal for %s, got %v", cfg.Name, err)
	}
}
