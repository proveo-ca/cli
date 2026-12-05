// SPEC: _spec/_plans/codex-sbx-readiness-and-recovery.puml
package sandbox

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCodexResumeCorruptionReportsRecovery(t *testing.T) {
	const id = "01a24441-9eda-7d10-bb95-f680ece6e80b"
	const db = "/home/agent/.codex/thread_history_1.sqlite"
	home := t.TempDir()
	dir := filepath.Join(home, ".codex", "sessions", "2026", "12", "04")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "rollout-2026-12-04T20-31-20-"+id+".jsonl"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	lines := []string{
		"Failed to resume session from /home/agent/.codex/sessions/2026/12/04/rollout-2026-12-04T20-31-20-" + id + ".jsonl:",
		"thread/resume failed: thread-store internal error: failed to open thread history DB at " + db + ":",
		"error returned from database: (code: 11) database disk image is malformed",
	}
	in := Input{Target: "codex", HomeRoot: home}
	item, ok := codexResumeCorruption(in, "sandbox-name", lines)
	if !ok {
		t.Fatal("expected a Codex history failure")
	}
	detail := strings.Join(item.Detail, "\n")
	for _, want := range []string{id, db, "sandbox-name", "retained in Proveo home", "proveo_codex_history_recover"} {
		if !strings.Contains(detail, want) {
			t.Errorf("missing %q in %s", want, detail)
		}
	}
	if _, ok := codexResumeCorruption(in, "sandbox-name", lines[2:]); ok {
		t.Error("generic SQLite corruption classified as failed Codex resume")
	}
	if _, ok := codexResumeCorruption(Input{Target: "claudecode"}, "sandbox-name", lines); ok {
		t.Error("non-Codex error classified as failed Codex resume")
	}
}
