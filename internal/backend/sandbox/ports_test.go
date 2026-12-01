//go:build !windows

// SPEC: _spec/internal/sbx/kept-sandbox-ports.puml
package sandbox

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/proveo-ca/proveo/internal/sbx"
)

func TestPublishHostReadsTheHostPortOfARecordedSpec(t *testing.T) {
	for spec, want := range map[string]int{"18083:8083": 18083, "127.0.0.1:18083:8083": 18083, "18083:8083/tcp": 18083, "8083": 0, "x:8083": 0} {
		got, ok := publishHost(spec)
		if got != want || ok != (want > 0) {
			t.Errorf("publishHost(%q) = %d, %v; want %d", spec, got, ok, want)
		}
	}
}

// heldPorts makes the host ports in held taken, every other one free.
func heldPorts(t *testing.T, held ...int) {
	t.Helper()
	prev := hostPortFree
	t.Cleanup(func() { hostPortFree = prev })
	hostPortFree = func(p int) bool { return !slices.Contains(held, p) }
}

func TestReservedHostPortsAreTheOtherSandboxesRecordedPorts(t *testing.T) {
	fakeSbx(t, guestDirect, 0, bundleEmpty)
	for name, publish := range map[string][]string{
		"stopped": {"18083:8083"}, "other": {"127.0.0.1:13000:3000"}, "gone": {"19000:9000"}, "own": {"18084:8084"},
	} {
		if err := writeReceipt(name, launchReceipt{Publish: publish}); err != nil {
			t.Fatal(err)
		}
	}
	listing(t, true, sbx.Listed{Name: "stopped", Status: "stopped"}, sbx.Listed{Name: "other", Status: "running"}, sbx.Listed{Name: "own", Status: "stopped"})
	if got := ReservedHostPorts("own"); !slices.Equal(got, []int{18083, 13000}) {
		t.Errorf("ReservedHostPorts = %v, want the listed sandboxes' recorded ports but this run's own", got)
	}
	listing(t, false)
	if got := ReservedHostPorts(""); got != nil {
		t.Errorf("ReservedHostPorts with no listing = %v, want none", got)
	}
}

// A stopped sandbox whose recorded host port another sandbox holds cannot start, so rm
// unpublishes that mapping before anything starts it, and only that mapping.
func TestRemoveKeptUnpublishesAHeldPortBeforeTheSandboxStarts(t *testing.T) {
	calls := fakeSbx(t, guestDirect, 0, bundleFails)
	if err := writeReceipt("sb", launchReceipt{Publish: []string{"18083:8083", "13000:3000"}}); err != nil {
		t.Fatal(err)
	}
	heldPorts(t, 18083)
	dir := keptStore(t, "sb")
	listing(t, true, sbx.Listed{Name: "sb", Agent: "proveo-claudecode", Status: "stopped", Workspaces: []string{gitRepo(t)}})
	captured(t)
	var said []string
	if err := RemoveKept("sb", dir, func(f string, a ...any) { said = append(said, f) }, false); err != nil {
		t.Fatalf("RemoveKept = %v", err)
	}
	log := sbxCalls(t, calls)
	unpublish, probe := strings.Index(log, "port unpublish sb 18083:8083"), strings.Index(log, "/run/sandbox/source")
	if unpublish < 0 || probe < 0 || unpublish > probe {
		t.Errorf("want the held mapping unpublished before the probe starts the sandbox:\n%s", log)
	}
	if strings.Contains(log, "13000:3000") || !strings.Contains(log, "rm --force sb") {
		t.Errorf("a free mapping was unpublished, or the sandbox was not removed:\n%s", log)
	}
	if len(said) == 0 || !strings.HasPrefix(said[0], "sbx port unpublish") {
		t.Errorf("reports = %q, want the unpublish named first", said)
	}
}

func TestRemoveKeptLeavesARunningSandboxsPortsToItsStop(t *testing.T) {
	calls := fakeSbx(t, guestDirect, 0, bundleFails)
	if err := writeReceipt("sb", launchReceipt{Publish: []string{"18083:8083"}}); err != nil {
		t.Fatal(err)
	}
	heldPorts(t, 18083)
	dir := keptStore(t, "sb")
	listing(t, true, sbx.Listed{Name: "sb", Agent: "proveo-claudecode", Status: "running", Workspaces: []string{gitRepo(t)}})
	captured(t)
	if err := RemoveKept("sb", dir, func(string, ...any) {}, true); err != nil {
		t.Fatalf("RemoveKept --stop = %v", err)
	}
	if log := sbxCalls(t, calls); strings.Contains(log, "port unpublish") {
		t.Errorf("--stop frees its own ports; nothing to unpublish:\n%s", log)
	}
}

func TestARefusedUnpublishKeepsTheSandboxAndItsRecord(t *testing.T) {
	calls := fakeSbx(t, guestDirect, 0, bundleFails)
	script := filepath.Join(filepath.Dir(calls), sbx.Binary)
	b, err := os.ReadFile(script)
	if err != nil {
		t.Fatal(err)
	}
	refuse := strings.Replace(string(b), "case \"$*\" in\n", "case \"$*\" in\n  'port unpublish'*) echo 'no such mapping' >&2; exit 1 ;;\n", 1)
	if err := os.WriteFile(script, []byte(refuse), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := writeReceipt("sb", launchReceipt{Publish: []string{"18083:8083"}}); err != nil {
		t.Fatal(err)
	}
	heldPorts(t, 18083)
	dir := keptStore(t, "sb")
	listing(t, true, sbx.Listed{Name: "sb", Agent: "proveo-claudecode", Status: "stopped", Workspaces: []string{gitRepo(t)}})
	screen, _ := captured(t)
	if err := RemoveKept("sb", dir, func(string, ...any) {}, false); !isReported(err) {
		t.Fatalf("RemoveKept = %v, want a printed refusal", err)
	}
	if log := sbxCalls(t, calls); strings.Contains(log, "rm --force") || strings.Contains(log, "/run/sandbox/source") {
		t.Errorf("a refused unpublish still started or removed the sandbox:\n%s", log)
	}
	if !strings.Contains(screen.String(), "no such mapping") || keptNames(dir) != "sb" {
		t.Errorf("the screen must quote sbx and the entry stay:\n%s", screen)
	}
	if r := readReceipt("sb"); r == nil || !slices.Equal(r.Publish, []string{"18083:8083"}) {
		t.Errorf("receipt publish = %+v; a mapping sbx kept stays recorded", r)
	}
}

// The probe quotes sbx's own error, not just its exit status.
func TestTheCloneProbeSaysWhySbxCouldNotStartTheSandbox(t *testing.T) {
	fakeSbx(t, "echo 'error: cannot start sandbox: port is already allocated' >&2; exit 125", 0, bundleEmpty)
	_, err := sandboxClone(Input{}, "sb")
	if err == nil || !strings.Contains(err.Error(), "cannot start sandbox: port is already allocated") {
		t.Errorf("sandboxClone = %v; want sbx's stderr in the error", err)
	}
}
