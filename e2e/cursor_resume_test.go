//go:build e2e

// SPEC: _spec/_plans/cursor-continuity-and-startup-diagnostics.puml
package e2e

import (
	"crypto/rand"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/proveo-ca/proveo/internal/sbx"
)

func TestCursorReusesRetainedSandboxForNativeResume(t *testing.T) {
	requireHarness(t, "cursor")
	if !sbx.StoreEntries()["cursor"].APIKey {
		t.Skip("Cursor resume needs a global sbx cursor secret (sbx secret set cursor)")
	}
	t.Setenv("CURSOR_API_KEY", "")
	bin, work, home := buildProveo(t), t.TempDir(), t.TempDir()
	env := []string{"PROVEO_HOME=" + home, "PROVEO_ENV_FILE=" + os.DevNull}

	sandbox := func(name string) sbx.Listed {
		t.Helper()
		rows, err := sbx.Inventory()
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range rows {
			if row.Name == name && row.ID != "" {
				return row
			}
		}
		t.Fatalf("no sandbox with a VM ID for %s", name)
		return sbx.Listed{}
	}

	first := launchKitWithCredentials(t, bin, "cursor", work, env, "", "broker")
	original := sandbox(first.name)
	out, rc := first.exec("timeout 60s agent create-chat", 90*time.Second)
	id := regexp.MustCompile(`\b[[:xdigit:]]{8}(?:-[[:xdigit:]]{4}){3}-[[:xdigit:]]{12}\b`).FindString(out)
	if rc != 0 || id == "" {
		t.Fatalf("Cursor could not create a native session (exit %d): %s", rc, out)
	}
	marker := "cursor-resume-" + rand.Text()
	prompt := "Reply with exactly " + marker + " without using tools."
	out, rc = first.exec(shellQuote([]string{"timeout", "120s", "agent", "--print", "--mode", "ask", "--trust", "--resume", id, prompt}), 2*time.Minute+15*time.Second)
	if rc != 0 || !strings.Contains(out, marker) {
		t.Fatalf("Cursor could not seed chat %s (exit %d): %s", id, rc, out)
	}
	if screen, ok := first.end(); !ok {
		t.Fatalf("Cursor run did not end: %s", tail(screen, 30))
	}
	retained := sandbox(first.name)
	if retained.ID != original.ID || !strings.EqualFold(retained.Status, "stopped") {
		t.Fatalf("retained sandbox = %+v, want stopped VM %s", retained, original.ID)
	}
	second := launchKitWithCredentials(t, bin, "cursor", work, env, first.name, "broker", "--resume", id)
	if resumed := sandbox(second.name); resumed.ID != original.ID {
		t.Fatalf("Cursor resumed in VM %s, want %s", resumed.ID, original.ID)
	}
	if !waitUntil(30*time.Second, func() bool {
		second.tend()
		return reachedPromptFor(second.last, "cursor") && strings.Contains(second.last, marker)
	}) || strings.Contains(strings.ToLower(second.last), "chat not found") {
		t.Fatalf("Cursor did not show history for chat %s at the resume prompt: %s", id, tail(second.last, 40))
	}
}
