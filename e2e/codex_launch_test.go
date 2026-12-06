//go:build e2e

// SPEC: _spec/internal/sbx/sbx-kit-v3.puml, _spec/internal/sbx/kit-image-source.puml
package e2e

import (
	"context"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/proveo-ca/proveo/internal/sbx"
	"github.com/proveo-ca/proveo/internal/schedule"
)

func TestCodexTaskCardCLIPrintsLaunch(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
	}{
		{name: "default"},
		{name: "explicit bypass", args: []string{"--dangerously-bypass-approvals-and-sandbox"}},
		{name: "alias", args: []string{"--yolo"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			work, home, state := t.TempDir(), t.TempDir(), t.TempDir()
			writeFile(t, filepath.Join(work, "README.md"), []byte("Codex task fixture\n"))
			gitInit(t, work)
			flags := []string{"--input", work, "--print"}
			if len(tc.args) > 0 {
				flags = append(append(flags, "--"), tc.args...)
			}
			_, job, err := schedule.NewAttendedJob(home, work, "codex", "", flags, "", "")
			if err != nil {
				t.Fatal(err)
			}
			env := append(childEnvArgsNoCredential(t), "PROVEO_HOME="+home,
				"PROVEO_STATE_ROOT="+state, "PROVEO_ENV_FILE=/dev/null")
			cmd := exec.Command("env", append(env, job.RunArgv(buildProveo(t))...)...)
			cmd.Dir = work
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("print Codex task launch: %v\n%s", err, out)
			}
			_, launch, ok := strings.Cut(string(out), "# in-sandbox\n")
			want := append([]string{"codex"}, tc.args...)
			if got := strings.Fields(launch); !ok || !slices.Equal(got, want) {
				t.Fatalf("Codex launch = %q, want %q\n%s", got, want, out)
			}
			t.Run("Codex parser", func(t *testing.T) {
				argv := append(strings.Fields(launch)[1:], "--version")
				out, err := codexImageCommand(t, t.Context(), "codex", argv...).CombinedOutput()
				if err != nil || !strings.Contains(string(out), "codex-cli ") {
					t.Fatalf("Codex rejected launch %q: %v\n%s", argv, err, out)
				}
			})
		})
	}
}

func TestCodexAdhocTaskReachesPromptOnSbx(t *testing.T) {
	failSkipsWhenOptedIn(t, dashboardLiveGate)
	requireHarness(t, "codex")
	launchReadyKit(t, buildProveo(t), "codex", readyWorkspace(t), readySpecs["codex"].ready, "--new", "--yes")
}

func TestCodexAdhocCreatePreservesHostEnvironment(t *testing.T) {
	failSkipsWhenOptedIn(t, dashboardLiveGate)
	requireSbx(t)
	image := harnessImage(t, "codex")
	home, state, work := t.TempDir(), t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(work, "README.md"), []byte("Codex create fixture\n"))
	t.Cleanup(func() {
		rows, err := sbx.Inventory()
		if err != nil {
			t.Errorf("list sandboxes for cleanup: %v", err)
			return
		}
		for _, row := range rows {
			if !strings.HasPrefix(row.Name, "codex-adhoc-") || !slices.ContainsFunc(row.Workspaces, func(path string) bool {
				return underRoot(workspacePath(path), state) || underRoot(workspacePath(path), work)
			}) {
				continue
			}
			if out, err := removeSandbox(t, row.Name); err != nil && !sbx.NotFound(out) {
				t.Errorf("clean up %s: %v\n%s", row.Name, err, out)
			}
		}
	})

	ctx, cancel := context.WithTimeout(t.Context(), durationEnv(t, "PROVEO_TEST_TIMEOUT", 8*time.Minute))
	defer cancel()
	env := append(noProviderCredentialEnv(t), "PROVEO_HOME="+home, "PROVEO_STATE_ROOT="+state,
		"PROVEO_MOUNT_GH_CONFIG=0", "PROVEO_AUTO_INSTALL_TOOLS=false")
	args := append(env, buildProveo(t), "run", "codex", "--new", "--yes",
		"--input", work, "--image", image, "--", "--version")
	cmd := exec.CommandContext(ctx, "env", args...)
	cmd.Dir = work
	cmd.WaitDelay = time.Second
	out, err := cmd.CombinedOutput()
	version := slices.ContainsFunc(strings.Split(stripSGR(string(out)), "\n"), func(line string) bool {
		return strings.HasPrefix(strings.TrimSpace(line), "codex-cli ")
	})
	if err != nil || !version {
		t.Fatalf("Codex did not start and print its version: %v\n%s", err, out)
	}
}
