//go:build e2e

// SPEC: _spec/defs/codex/codex-topology.puml
package e2e

import (
	"context"
	"os/exec"
	"testing"
)

func codexImageCommand(t *testing.T, ctx context.Context, executable string, args ...string) *exec.Cmd {
	t.Helper()
	requireDocker(t)
	image := harnessImageName("codex")
	if !dockerImagePresent(t, image) {
		t.Skipf("harness image %s not built (mise run build codex)", image)
	}
	options := []string{"run", "--rm", "--init", "-i", "--network", "none", "--entrypoint", executable, image}
	return exec.CommandContext(ctx, "docker", append(options, args...)...)
}
