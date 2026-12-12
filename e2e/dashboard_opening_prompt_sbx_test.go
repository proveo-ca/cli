//go:build e2e && !windows

// SPEC: _spec/internal/dashboard/workspace-instances.puml
package e2e

import (
	"errors"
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
	"github.com/proveo-ca/proveo/internal/sbx"
	"github.com/proveo-ca/proveo/internal/schedule"
	"github.com/proveo-ca/proveo/internal/workspace"
)

func TestDashboardOpeningPromptAcrossHarnessImagesOnSbx(t *testing.T) {
	failSkipsWhenOptedIn(t, dashboardLiveGate)
	requireTmux(t)
	requireSbx(t)
	if err := sandbox.CheckAdmission(workspace.RealPath(t.TempDir())); err != nil {
		t.Fatalf("opening-prompt matrix blocked before submission: %v", err)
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
	home, tmux := openingPromptQueue(t)
	var admissionDeadline time.Time
	for _, target := range targets {
		t.Run(target, func(t *testing.T) {
			failSkipsWhenOptedIn(t, dashboardLiveGate)
			requireHarness(t, target)
			testDashboardOpeningPrompt(t, home, target, tmux, &admissionDeadline)
		})
	}
	admissionDeadline = time.Now().Add(12 * time.Minute)
	dispatch := exec.CommandContext(t.Context(), bin, "schedule", "dispatch")
	dispatch.Stdout, dispatch.Stderr = os.Stdout, os.Stderr
	if err := dispatch.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = dispatch.Wait() })
}

func openingPromptQueue(t *testing.T) (string, schedule.TmuxRunner) {
	t.Helper()
	home := workspace.RealPath(t.TempDir())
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
	if err := schedule.NewTmux("opening-prompt-queue", tmux).Start(80, 24, "cat"); err != nil {
		t.Fatal(err)
	}
	return home, tmux
}

func testDashboardOpeningPrompt(t *testing.T, home, target string, tmux schedule.TmuxRunner, admissionDeadline *time.Time) {
	t.Helper()
	work := workspace.RealPath(t.TempDir())
	writeFile(t, filepath.Join(work, "README.md"), []byte("# Opening prompt fixture\n"))
	gitInit(t, work)

	const file = "opening-prompt.txt"
	marker := fmt.Sprintf("proveo-opening-%s-%d", target, time.Now().UnixNano())
	name, job, err := schedule.NewAttendedJob(home, work, target, "opening-prompt", nil, "", "")
	if err != nil {
		t.Fatal(err)
	}
	reportRoot := schedule.LogDir(home, name)
	prompt := fmt.Sprintf("In the mounted .report directory under %q, append exactly one line %s to %s. Use a file or shell tool, then stop. Do not modify the checkout.", reportRoot, marker, file)
	writeFile(t, job.PromptFile, []byte(prompt))
	if err := schedule.Submit(home, name, "dashboard", job, time.Now()); err != nil {
		t.Fatal(err)
	}
	sess := schedule.NewTmux(schedule.SessionName(name), tmux)
	registerInterruptCleanup(t, func() { cleanupOpeningPromptJob(t, home, name, work, sess) })
	t.Parallel()
	awaitOpeningPromptAdmission(t, home, name, sess, *admissionDeadline)
	w := newWatcher(t, sess)
	dialogs := append(slices.Clone(firstRunDialogs),
		tuiDialog{"Do you trust the files in this folder?", []string{"Enter"}})
	if target == "hermes" {
		dialogs = append(dialogs, tuiDialog{"→ (●) No thanks", []string{"Enter"}})
	}
	receipt := filepath.Join(reportRoot, "*.report", file)
	var acknowledged string
	w.until("the opening prompt acknowledgment", durationEnv(t, "PROVEO_TEST_TIMEOUT", 3*time.Minute), func() bool {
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
		if target == "hermes" && strings.Contains(screen, "Set up a provider now? [Y/n]") {
			t.Skip("Hermes is waiting for an inference provider before it can accept the opening prompt")
		}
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

func awaitOpeningPromptAdmission(t *testing.T, home, name string, sess *schedule.TmuxSession, deadline time.Time) {
	t.Helper()
	var state schedule.QueueState
	var reason, screen string
	for time.Now().Before(deadline) {
		if pane, err := sess.CaptureAll(); err == nil {
			screen = pane
		}
		if strings.Contains(screen, "Created sandbox ") {
			return
		}
		q, err := schedule.ReadQueue(home)
		if err != nil {
			t.Fatal(err)
		}
		for _, item := range q {
			if item.Name != name {
				continue
			}
			state, reason = item.State, item.Reason
			if item.State == schedule.Attention {
				t.Fatalf("sandbox did not start: %s%s", item.Reason, diagnostics(screen))
			}
		}
		time.Sleep(time.Second)
	}
	if reason != "" {
		t.Fatalf("sandbox did not start within the admission window (queue state %s): %s", state, reason)
	}
	t.Fatalf("sandbox did not start within the admission window (queue state %s)%s", state, diagnostics(screen))
}

func cleanupOpeningPromptJob(t *testing.T, home, name, work string, sess *schedule.TmuxSession) {
	t.Helper()
	timeout := durationEnv(t, "PROVEO_TEST_TEARDOWN", 3*time.Minute)
	for deadline := time.Now().Add(timeout); ; {
		_, err := schedule.DropDashboardJob(home, name)
		if err == nil {
			break
		}
		if !errors.Is(err, schedule.ErrQueueBusy) || !time.Now().Before(deadline) {
			t.Errorf("drop opening-prompt job %s: %v", name, err)
			break
		}
	}
	pid, _ := sess.PanePID()
	killAndAwait(t, sess, pid, timeout)
	rows, err := sbx.Inventory()
	if err != nil {
		t.Errorf("could not verify opening-prompt sandbox cleanup: %v", err)
		return
	}
	for _, row := range rows {
		if !slices.ContainsFunc(row.Workspaces, func(path string) bool {
			return workspace.RealPath(workspacePath(path)) == work
		}) {
			continue
		}
		if out, err := removeSandbox(t, row.Name); err != nil && !sbx.NotFound(out) {
			t.Errorf("remove opening-prompt sandbox %s: %v\n%s", row.Name, err, out)
		}
	}
}
