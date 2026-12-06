//go:build e2e

// SPEC: _spec/defs/codex/codex-topology.puml, _spec/packages/lib/config-seeding-and-persistence.puml
package e2e

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	proveo "github.com/proveo-ca/proveo"
	"github.com/proveo-ca/proveo/internal/manifest"
	"github.com/proveo-ca/proveo/internal/proveohome"
)

func codexHomeMount(t *testing.T) manifest.Home {
	t.Helper()
	ms, err := manifest.LoadFS(proveo.Manifests)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range ms {
		if m.Name == "codex" {
			return m.Home
		}
	}
	t.Fatal("no codex manifest")
	return manifest.Home{}
}

const restoredDaemonStart = "Starting daemon in restored home"

const codexDaemonRoundTrip = `
set -euo pipefail
source /entrypoint-lib.sh
unset PROVEO_HOME
fixture=$(mktemp -d "$HOME/proveo-daemon.XXXXXX")
export PROVEO_STATE_HOME="$fixture/state" PROVEO_CONFIG_DIRS="$1"
export HOME="$fixture/first" CODEX_HOME="$fixture/first/.codex"
mkdir -p "$PROVEO_STATE_HOME" "$CODEX_HOME" "$fixture/second/.codex"
proveo_sync_config restore
codex app-server daemon start >"$fixture/first-start"
if ! grep -Eq '"status"[[:space:]]*:[[:space:]]*"started"' "$fixture/first-start"; then
  cat "$fixture/first-start"
  exit 1
fi
printf 'hide_agent_reasoning = false\n' > "$CODEX_HOME/config.toml"
codex app-server daemon stop
proveo_sync_config save
export HOME="$fixture/second" CODEX_HOME="$fixture/second/.codex"
proveo_sync_config restore
test -f "$CODEX_HOME/config.toml"
printf '%s\n' '` + restoredDaemonStart + `'
codex app-server daemon start
`

func codexDaemonAcrossHomes(t *testing.T, set string) (string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	cmd := codexImageCommand(t, ctx, "bash", "-c", codexDaemonRoundTrip, filepath.Base(t.Name()), set)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestCodexDaemonStartsInEverySandboxAfterAHomeRoundTrip(t *testing.T) {
	out, err := codexDaemonAcrossHomes(t, proveohome.ConfigSet(codexHomeMount(t)))
	if err != nil || !strings.Contains(out, `"status":"started"`) {
		t.Fatalf("the second sandbox's daemon did not start: %v\n%s", err, out)
	}
}

func TestCodexDaemonRoundTripWithoutTransientReproducesTheReport(t *testing.T) {
	home := codexHomeMount(t)
	for i := range home.Mounts {
		home.Mounts[i].Transient = nil
	}
	out, err := codexDaemonAcrossHomes(t, proveohome.ConfigSet(home))
	_, restored, started := strings.Cut(out, restoredDaemonStart)
	if !started {
		t.Fatalf("fixture did not reach the restored home: %v\n%s", err, out)
	}
	if strings.Contains(restored, "daemon executable not found") {
		return
	}
	if err != nil && strings.Contains(restored, "the daemon or updater is starting or running") {
		t.Log("the copied daemon state prevented package repair")
		return
	}
	if err != nil || !strings.Contains(out, `"status":"started"`) {
		t.Fatalf("unexpected daemon restart result: %v\n%s", err, out)
	}
	t.Log("the current Codex repairs a synced daemon install")
}
