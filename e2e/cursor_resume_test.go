//go:build e2e

// SPEC: _spec/_plans/cursor-continuity-and-startup-diagnostics.puml
package e2e

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/proveo-ca/proveo/internal/sbx"
)

func TestCursorReusesRetainedSandboxForNativeResume(t *testing.T) {
	requireHarness(t, "cursor")
	requireHarnessCredential(t, "cursor")
	bin, work, home := buildProveo(t), t.TempDir(), t.TempDir()
	t.Setenv("CURSOR_API_KEY", hostEnvValue(t, "CURSOR_API_KEY"))
	env := []string{"PROVEO_HOME=" + home}

	first := launchKit(t, bin, "cursor", work, env)
	out, rc := first.exec("timeout 60s agent create-chat", 90*time.Second)
	id := regexp.MustCompile(`\b[[:xdigit:]]{8}(?:-[[:xdigit:]]{4}){3}-[[:xdigit:]]{12}\b`).FindString(out)
	if rc != 0 || id == "" {
		t.Fatalf("Cursor could not create a native session (exit %d): %s", rc, out)
	}
	if screen, ok := first.end(); !ok || !sbx.Exists(first.name) || sbx.Running(first.name) {
		t.Fatalf("Cursor sandbox did not stop and retain history: %s", tail(screen, 30))
	}
	second := launchKitWithExisting(t, bin, "cursor", work, env, first.name, "--resume", id)
	if second.name != first.name {
		t.Fatalf("Cursor resumed in %s, want %s", second.name, first.name)
	}
	if !waitUntil(30*time.Second, func() bool {
		second.tend()
		return reachedPromptFor(second.last, "cursor")
	}) || strings.Contains(strings.ToLower(second.last), "chat not found") {
		t.Fatalf("Cursor did not reach a native resume prompt: %s", tail(second.last, 40))
	}
}
