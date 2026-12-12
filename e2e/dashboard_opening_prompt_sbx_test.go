//go:build e2e && !windows

// SPEC: _spec/internal/dashboard/workspace-instances.puml
package e2e

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/proveo-ca/proveo/internal/backend/sandbox"
	"github.com/proveo-ca/proveo/internal/manifest"
	"github.com/proveo-ca/proveo/internal/schedule"
	"github.com/proveo-ca/proveo/internal/workspace"
)

func TestDashboardOpeningPromptAcrossHarnessImagesOnSbx(t *testing.T) {
	failSkipsWhenOptedIn(t, dashboardLiveGate)
	requireTmux(t)
	requireSbx(t)
	if err := sandbox.CheckAdmission(workspace.RealPath(t.TempDir())); err != nil {
		t.Fatalf("opening-prompt suite cannot admit one sandbox: %v. If retained state is limiting, set TMPDIR to a directory on a filesystem with enough headroom", err)
	}

	harnesses, err := manifest.Load(filepath.Join(repoRoot(t), "defs"))
	if err != nil {
		t.Fatal(err)
	}
	var targets []string
	for _, harness := range harnesses {
		for target := range harness.Images {
			targets = append(targets, target)
		}
	}
	slices.Sort(targets)
	bin := buildProveo(t)
	for _, target := range targets {
		t.Run(target, func(t *testing.T) {
			failSkipsWhenOptedIn(t, dashboardLiveGate)
			requireHarness(t, target)
			testDashboardOpeningPrompt(t, bin, target)
		})
	}
}

func testDashboardOpeningPrompt(t *testing.T, bin, target string) {
	t.Helper()
	home := workspace.RealPath(t.TempDir())
	work := workspace.RealPath(t.TempDir())
	writeFile(t, filepath.Join(work, "README.md"), []byte("# Opening prompt fixture\n"))
	gitInit(t, work)
	sweepSandboxesAfter(t)

	socketRoot, err := os.MkdirTemp("/tmp", "proveo-e2e-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(socketRoot) })
	t.Setenv("TMUX", "")
	t.Setenv("TMUX_TMPDIR", socketRoot)
	t.Setenv("PROVEO_HOME", home)
	t.Setenv("PROVEO_STATE_ROOT", filepath.Join(home, "state"))
	t.Setenv("PROVEO_WIZARD", "off")
	t.Setenv("PROVEO_AGENT_UPDATE", "off")
	t.Setenv("PROVEO_AUTO_PROVISION", "1")
	t.Setenv("PROVEO_GIT_SYNC", "off")
	t.Setenv("PROVEO_ENV_FILE", writeAgentEnvFile(t))
	tmux := func(args ...string) (string, error) {
		out, err := exec.Command("tmux", append([]string{"-f", "/dev/null", "-u"}, args...)...).CombinedOutput()
		return string(out), err
	}
	t.Cleanup(func() { _, _ = tmux("kill-server") })

	const file = "opening-prompt.txt"
	marker := fmt.Sprintf("proveo-opening-%s-%d", target, time.Now().UnixNano())
	reportRoot := filepath.Join(home, "logs", "schedule")
	prompt := fmt.Sprintf("In the mounted .report directory under %q, append exactly one line %s to %s. Use a file or shell tool, then stop. Do not modify the checkout.", reportRoot, marker, file)
	name, job, err := schedule.NewAttendedJob(home, work, target, "opening-prompt", nil, prompt, "")
	if err != nil {
		t.Fatal(err)
	}
	snapshot := filepath.Join(home, "dashboard-jobs", name, "job.json")
	if err := schedule.Launch(home, bin, name, "dashboard", job, tmux, snapshot); err != nil {
		t.Fatal(err)
	}
	sess := schedule.NewTmux(schedule.SessionName(name), tmux)
	defer sess.Kill()
	w := newWatcher(t, sess)
	dialogs := append(slices.Clone(firstRunDialogs),
		tuiDialog{"Do you trust the files in this folder?", []string{"Enter"}})
	receipt := filepath.Join(schedule.LogDir(home, name), "*.report", file)
	var acknowledged string
	w.until("the opening prompt acknowledgment", durationEnv(t, "PROVEO_TEST_TIMEOUT", 8*time.Minute), func() bool {
		answerDialogs(t, sess, dialogs)
		paths, err := filepath.Glob(receipt)
		if err != nil {
			t.Fatal(err)
		}
		if len(paths) == 1 {
			acknowledged = readIn(filepath.Dir(paths[0]), file)
			if acknowledged != "" {
				return true
			}
		}
		screen := w.Screen()
		if strings.Contains(screen, "Not logged in · Please run /login") ||
			credentialUnavailable.MatchString(screen) {
			if strings.Contains(screen, marker) && strings.Contains(screen, "Once fixed, resend your message") {
				t.Log("the harness shows the submitted opening prompt and asks to resend it after authentication")
			}
			t.Skipf("%s credentials blocked the turn before it could write the opening-prompt acknowledgment", target)
		}
		return false
	})
	if acknowledged != marker+"\n" {
		t.Fatalf("opening prompt acknowledgment = %q, want one line %q", acknowledged, marker)
	}
}
