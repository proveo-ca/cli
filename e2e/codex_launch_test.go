//go:build e2e

// SPEC: _spec/internal/sbx/sbx-kit-v3.puml
package e2e

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/proveo-ca/proveo/internal/backend/sandbox"
	"github.com/proveo-ca/proveo/internal/sbx"
)

func TestCodexParsesSandboxWorkloadLaunch(t *testing.T) {
	bin, err := exec.LookPath("codex")
	if err != nil {
		t.Skip("codex is not on PATH")
	}
	for _, args := range [][]string{
		{"--version"},
		{"--dangerously-bypass-approvals-and-sandbox", "--version"},
		{"--yolo", "--version"},
	} {
		cfg, workload, _ := sandbox.Spec(sandbox.Input{
			Target: "codex",
			Image:  "proveo/codex:local",
			Extra:  args,
			Lookup: func(string) string { return "" },
		})
		argv := sbx.Launched(workload.Entrypoint, workload.Recipe.Cmd, sbx.Reattach(cfg).Command)
		if len(argv) == 0 || argv[0] != "codex" {
			t.Fatalf("expected a Codex launch, got %q", argv)
		}
		out, err := exec.Command(bin, argv[1:]...).CombinedOutput()
		if err != nil || !strings.Contains(string(out), "codex-cli ") {
			t.Errorf("Codex rejected launch %q: %v\n%s", argv, err, out)
		}
	}
}
