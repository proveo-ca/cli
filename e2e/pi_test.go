//go:build e2e

// SPEC: _spec/defs/pi/pi-harness.puml
package e2e

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/proveo-ca/proveo/internal/sbx"
)

func TestPiWorkloadMountsItsNativeHome(t *testing.T) {
	if ok, why := sbx.Available(); !ok {
		t.Skipf("sbx unavailable: %s", why)
	}
	kit, out := renderWorkload(t, "pi")
	if got := filepath.Base(kit); got != "proveo-pi" {
		t.Fatalf("workload basename = %q", got)
	}
	create := printedLine(t, out, "# sandbox")
	state, ok := envValInCmd(create, sbx.StateHomeVar)
	if !ok || state == "" {
		t.Fatalf("create has no state home:\n%s", create)
	}
	want := filepath.Join(state, "pi", "agent")
	if actual, _ := envValInCmd(create, "PI_CODING_AGENT_DIR"); actual != want {
		t.Errorf("Pi's home = %q, want %q", actual, want)
	}
	if !slices.Contains(createArgv(create), want) {
		t.Errorf("create does not mount Pi's home at %q:\n%s", want, create)
	}
	if info, err := os.Stat(want); err != nil || !info.IsDir() {
		t.Errorf("Pi's state directory was not created: %v", err)
	}
}
