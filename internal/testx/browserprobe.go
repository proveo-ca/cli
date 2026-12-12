// SPEC: _spec/internal/sbx/isolated-browser-profiles.puml
package testx

import (
	"os"
	"os/exec"
	"testing"
)

func BuildBrowserProbe(t *testing.T, root, arch, output string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "go", "build", "-o", output, "./internal/testx/browserprobe")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOOS=linux", "GOARCH="+arch, "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build browser probe: %v\n%s", err, out)
	}
}
