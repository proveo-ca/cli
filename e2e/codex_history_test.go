//go:build e2e

// SPEC: _spec/defs/codex/codex-topology.puml
package e2e

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/proveo-ca/proveo/internal/sbx"
)

const recoveryThread = "cb4a115a-02e3-47c7-b0f1-102b61fd6120"

const recoveryRollout = `{"timestamp":"2026-12-05T10:00:00.000Z","type":"session_meta","payload":{"id":"cb4a115a-02e3-47c7-b0f1-102b61fd6120","timestamp":"2026-12-05T10:00:00.000Z","cwd":"/tmp","originator":"codex_cli_rs","cli_version":"0.173.0","source":"cli","model_provider":"openai"}}
{"timestamp":"2026-12-05T10:00:01.000Z","type":"event_msg","payload":{"type":"task_started","turn_id":"718bafeb-9c25-4de3-a389-a36b67fa8653","model_context_window":128000}}
{"timestamp":"2026-12-05T10:00:02.000Z","type":"event_msg","payload":{"type":"user_message","message":"Check the staged history."}}
{"timestamp":"2026-12-05T10:00:03.000Z","type":"event_msg","payload":{"type":"agent_message","message":"Staged history is readable."}}
{"timestamp":"2026-12-05T10:00:04.000Z","type":"event_msg","payload":{"type":"task_complete","turn_id":"718bafeb-9c25-4de3-a389-a36b67fa8653","last_agent_message":"Staged history is readable."}}
`

func seedCodexRollout(t *testing.T, home string) {
	t.Helper()
	dir := filepath.Join(home, ".codex", "sessions", "2026", "12", "05")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "rollout-2026-12-05T10-00-00-"+recoveryThread+".jsonl"), []byte(recoveryRollout))
}

func codexHistoryTool(t *testing.T) (string, string) {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is unavailable")
	}
	if err := exec.Command(node, "--disable-warning=ExperimentalWarning", "-e",
		`if (typeof require("node:sqlite").backup !== "function") process.exit(1)`).Run(); err != nil {
		t.Skip("node:sqlite backup is unavailable")
	}
	return node, filepath.Join(repoRoot(t), "defs", "codex", "history-state.cjs")
}

func TestCodexSQLiteRoundTripPreservesWALAndRejectsStalePublish(t *testing.T) {
	node, helper := codexHistoryTool(t)
	host, first, stale, fresh := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
	invoke := func(mode, guest string) (string, error) {
		out, err := exec.Command(node, "--disable-warning=ExperimentalWarning", helper, mode, host, guest).CombinedOutput()
		return string(out), err
	}
	must := func(mode, guest string) {
		t.Helper()
		if out, err := invoke(mode, guest); err != nil {
			t.Fatalf("%s: %v\n%s", mode, err, out)
		}
	}
	must("restore", first)
	must("restore", stale)
	firstDB := filepath.Join(first, "thread_history_1.sqlite")
	writer := exec.Command(node, "--disable-warning=ExperimentalWarning", "-e", `
const { DatabaseSync } = require('node:sqlite');
const db = new DatabaseSync(process.argv[1]);
db.exec("PRAGMA journal_mode=WAL; CREATE TABLE history (turn); INSERT INTO history VALUES (12);");
process.stdout.write('ready\n');
process.stdin.resume();
`, firstDB)
	input, err := writer.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	output, err := writer.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := writer.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = input.Close(); _ = writer.Wait() })
	var ready [6]byte
	if _, err := io.ReadFull(output, ready[:]); err != nil || string(ready[:]) != "ready\n" {
		t.Fatalf("SQLite fixture did not start: %q, %v", ready, err)
	}
	must("save", first)
	orphan := filepath.Join(host, ".proveo-sqlite", "v2", "generation-interrupted")
	if err := os.Mkdir(orphan, 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(orphan, "thread_history_1.sqlite"), []byte("unpublished data"))
	must("restore", fresh)
	freshDB := filepath.Join(fresh, "thread_history_1.sqlite")
	read := exec.Command(node, "--disable-warning=ExperimentalWarning", "-e", `
const { DatabaseSync } = require('node:sqlite');
const db = new DatabaseSync(process.argv[1], { readOnly: true });
console.log(db.prepare("SELECT turn FROM history").get().turn);
`, freshDB)
	if out, err := read.CombinedOutput(); err != nil || strings.TrimSpace(string(out)) != "12" {
		t.Fatalf("lost the committed WAL row: %v\n%s", err, out)
	}
	legacyHome := t.TempDir()
	legacyStore := filepath.Join(legacyHome, ".proveo-sqlite")
	legacyGeneration := filepath.Join(legacyStore, "generation-from-v1")
	if err := os.MkdirAll(legacyGeneration, 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(legacyGeneration, "thread_history_1.sqlite"), mustRead(t, freshDB))
	writeFile(t, filepath.Join(legacyStore, "current"), []byte("generation-from-v1"))
	migrated := t.TempDir()
	for _, mode := range []string{"restore", "save"} {
		if out, err := exec.Command(node, "--disable-warning=ExperimentalWarning", helper, mode, legacyHome, migrated).CombinedOutput(); err != nil {
			t.Fatalf("migrate v1 (%s): %v\n%s", mode, err, out)
		}
	}
	if got := mustRead(t, filepath.Join(legacyStore, "current")); string(got) != "generation-from-v1" {
		t.Fatal("v2 publication changed the v1 pointer")
	}
	migratedPointer := filepath.Join(legacyStore, "v2", "current")
	published := mustRead(t, migratedPointer)
	if len(published) == 0 {
		t.Fatal("v2 publication omitted a migrated snapshot")
	}
	if err := os.Mkdir(filepath.Join(legacyStore, "v2", "publish-lock"), 0o700); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(node, "--disable-warning=ExperimentalWarning", helper, "save", legacyHome, migrated).CombinedOutput()
	if err == nil || !bytes.Contains(out, []byte("publication lock held at")) ||
		!bytes.Equal(published, mustRead(t, migratedPointer)) {
		t.Fatalf("contended publication: %v\n%s", err, out)
	}
	if err := os.WriteFile(filepath.Join(stale, "thread_history_1.sqlite"), mustRead(t, freshDB), 0o600); err != nil {
		t.Fatal(err)
	}
	pointer := filepath.Join(host, ".proveo-sqlite", "v2", "current")
	before := mustRead(t, pointer)
	staleOut, err := invoke("save", stale)
	if err == nil || !strings.Contains(staleOut, "validated snapshot retained at") {
		t.Fatalf("stale save: %v\n%s", err, staleOut)
	}
	if !bytes.Equal(before, mustRead(t, pointer)) {
		t.Fatal("stale save changed the published generation")
	}
	broken := filepath.Join(first, "broken.sqlite")
	writeFile(t, broken, []byte("deliberately corrupt"))
	if out, err := invoke("save", first); err == nil || !strings.Contains(out, "Codex history") {
		t.Fatalf("corrupt save: %v\n%s", err, out)
	}
	if !bytes.Equal(before, mustRead(t, pointer)) {
		t.Fatal("corrupt save replaced the valid generation")
	}
}

func TestCodexStagedResumeRecoversRolloutInSandbox(t *testing.T) {
	requireSbx(t)
	requireTmux(t)
	harnessImage(t, "codex")
	home, work := t.TempDir(), t.TempDir()
	seedCodexRollout(t, home)
	k := launchKit(t, buildProveo(t), "codex", work, []string{"PROVEO_HOME=" + home})
	const legacy = "deliberately corrupt SQLite data"
	script := `set -e
source /entrypoint-lib.sh
fixture=$(mktemp -d)
mkdir -p "$fixture/.codex"
printf '%s' '` + legacy + `' > "$fixture/.codex/thread_history_1.sqlite"
mkdir -p "$fixture/.codex/sessions"
cp -R "${CODEX_HOME:-$HOME/.codex}/sessions/." "$fixture/.codex/sessions/"
if proveo-codex-history restore "$fixture/.codex" "$fixture/guest"; then
  exit 1
fi
proveo-codex-history recover "$fixture/.codex" "$fixture/guest" ` + recoveryThread + `
test "$(cat "$fixture/.codex/thread_history_1.sqlite")" = '` + legacy + `'
`
	if out, rc := k.exec(script, time.Minute); rc != 0 || !strings.Contains(out, "with 1 turn(s)") {
		t.Fatalf("staged resume exited %d:\n%s", rc, out)
	}
}

func TestCodexStagedResumePreservesCorruptOriginal(t *testing.T) {
	node, helper := codexHistoryTool(t)
	if _, err := exec.LookPath("codex"); err != nil {
		t.Skip("codex is unavailable")
	}
	home, guest := t.TempDir(), t.TempDir()
	seedCodexRollout(t, home)
	host := filepath.Join(home, ".codex")
	original := filepath.Join(host, "thread_history_1.sqlite")
	originalData := []byte("deliberately corrupt SQLite data")
	writeFile(t, original, originalData)
	if out, err := exec.Command(node, "--disable-warning=ExperimentalWarning", helper, "restore", host, guest).CombinedOutput(); err == nil {
		t.Fatalf("corrupt legacy restore succeeded:\n%s", out)
	}
	out, err := exec.Command(node, "--disable-warning=ExperimentalWarning", helper, "recover", host, guest, recoveryThread).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "with 1 turn(s)") {
		t.Fatalf("resume probe: %v\n%s", err, out)
	}
	if !bytes.Equal(mustRead(t, original), originalData) {
		t.Fatal("staged recovery modified the corrupt original")
	}
	_, staged, ok := strings.Cut(strings.TrimSpace(string(out)), "in staged Codex home ")
	if !ok || !filepath.IsAbs(staged) {
		t.Fatalf("no staged Codex home in %q", out)
	}
	fresh := t.TempDir()
	restored, err := exec.Command(node, "--disable-warning=ExperimentalWarning", helper, "restore", staged, fresh).CombinedOutput()
	if err != nil {
		t.Fatalf("restore Codex's reconstructed databases: %v\n%s", err, restored)
	}
	if got, _ := filepath.Glob(filepath.Join(fresh, "*.sqlite")); len(got) == 0 {
		t.Fatal("restore lost Codex's reconstructed SQLite state")
	}
}

func installCodexHistoryTool(t *testing.T) string {
	t.Helper()
	_, helper := codexHistoryTool(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "proveo-codex-history"), mustRead(t, helper), 0o700); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestCodexSQLitePublicationAcrossSandboxes(t *testing.T) {
	requireSbx(t)
	requireTmux(t)
	image := harnessImage(t, "codex")
	version, err := sbx.Version()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("sbx %s, Codex image %s (%s)", version, image, sbx.LocalImageID(image))
	binary, home := buildProveo(t), t.TempDir()
	env := []string{"PROVEO_HOME=" + home}
	first := launchKit(t, binary, "codex", t.TempDir(), env)
	second := launchKit(t, binary, "codex", t.TempDir(), env)
	const prelude = `set -euo pipefail
shared="$PROVEO_STATE_HOME/.codex/.proveo-sqlite-e2e"
mkdir -p "$shared"
guest=$(mktemp -d)
proveo-codex-history restore "$shared" "$guest"
`
	run := func(k *kitRun, script string) string {
		t.Helper()
		out, code := k.exec(script, time.Minute)
		if code != 0 {
			t.Fatalf("sandbox %s exited %d:\n%s", k.name, code, out)
		}
		return out
	}
	owner := make(chan string, 1)
	defer func() {
		_ = os.WriteFile(filepath.Join(home, ".codex", ".proveo-sqlite-e2e", "release"), nil, 0o600)
	}()
	go func() {
		out, code, ok := first.try(prelude+`
lock="$shared/.proveo-sqlite/v2/publish-lock"
mkdir "$lock"
trap 'rmdir "$lock"' EXIT
touch "$shared/locked"
for ((i=0; i<400; i++)); do
  if test -f "$shared/release"; then exit 0; fi
  sleep 0.1
done
exit 1
`, time.Minute)
		if !ok || code != 0 {
			owner <- out
			return
		}
		close(owner)
	}()
	run(second, prelude+`
for ((i=0; i<100; i++)); do
  test ! -f "$shared/locked" || break
  sleep 0.1
done
test -f "$shared/locked"
node --disable-warning=ExperimentalWarning - "$guest" <<'JS'
const { DatabaseSync } = require('node:sqlite');
const db = new DatabaseSync(process.argv[2] + '/fixture.sqlite');
db.exec('CREATE TABLE history (turn); INSERT INTO history VALUES (12)');
db.close();
JS
if result=$(proveo-codex-history save "$shared" "$guest" 2>&1); then
  printf 'unexpected publication while a different sandbox held the lock\n' >&2
  exit 1
fi
printf '%s\n' "$result" | grep -F 'validated snapshot retained at'
printf '%s\n' "$result" | grep -F 'publication lock held at'
test ! -e "$shared/.proveo-sqlite/v2/current"
touch "$shared/release"
proveo-codex-history save "$shared" "$guest"
`)
	select {
	case out, failed := <-owner:
		if failed {
			t.Fatalf("lock holder failed:\n%s", out)
		}
	case <-time.After(time.Minute):
		t.Fatal("lock holder did not exit")
	}
	run(first, prelude+`
node --disable-warning=ExperimentalWarning - "$guest" <<'JS'
const { DatabaseSync } = require('node:sqlite');
const db = new DatabaseSync(process.argv[2] + '/fixture.sqlite', { readOnly: true });
if (db.prepare('SELECT turn FROM history').get().turn !== 12) process.exit(1);
db.close();
JS
`)
}
