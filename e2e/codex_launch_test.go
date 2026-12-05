//go:build e2e

// SPEC: _spec/internal/sbx/sbx-kit-v3.puml
package e2e

import (
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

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
				bin, err := exec.LookPath("codex")
				if err != nil {
					t.Skip("codex is not on PATH")
				}
				argv := append(strings.Fields(launch)[1:], "--version")
				out, err := exec.Command(bin, argv...).CombinedOutput()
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
