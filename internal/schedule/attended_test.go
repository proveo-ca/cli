// SPEC: _spec/internal/dashboard/workspace-instances.puml
package schedule

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestAttendedSessionTypesNothingWithoutAPromptAndEndsDone(t *testing.T) {
	fastWatch(t)
	home := t.TempDir()
	prompt := filepath.Join(home, "p")
	if err := os.WriteFile(prompt, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	polls := 0
	f := &fakeTmux{pane: "❯ ", alive: true, gone: func() bool { polls++; return polls > 3 }}
	res := Watch(home, "codex-1a2b", "dashboard", "t.log", Job{Target: "codex", New: true, Mode: ModeAttended, PromptFile: prompt}, f.run, nil)
	if len(f.typed) != 0 || len(f.keys) != 0 || f.killed {
		t.Errorf("an attended session is the operator's: typed %q keys %q killed %v", f.typed, f.keys, f.killed)
	}
	if res.Outcome != "done" || !strings.HasPrefix(res.Detail, "attended session closed") {
		t.Errorf("result %q: %s", res.Outcome, res.Detail)
	}
}

func TestAttendedSessionTypesAnOpeningPromptOncePlain(t *testing.T) {
	fastWatch(t)
	home := t.TempDir()
	prompt := filepath.Join(home, "p")
	if err := os.WriteFile(prompt, []byte("Check the\nthree branches."), 0o600); err != nil {
		t.Fatal(err)
	}
	f := &fakeTmux{alive: true, endOn: "Check"}
	panes := []string{"a newer codex agent is available", "› Ask Codex to do anything\n? for shortcuts",
		"Folder access\n› 1. Trust and continue", "› Ask Codex to do anything\n← for agents · ? for shortcuts"}
	run := func(args ...string) (string, error) {
		if args[0] == "capture-pane" && len(panes) > 0 {
			f.pane, panes = panes[0], panes[1:]
		}
		if (args[0] == "set-buffer" || args[0] == "send-keys") && len(panes) > 0 {
			t.Fatalf("sent %q before the conversation opened", args)
		}
		if args[0] == "set-buffer" {
			f.typed = append(f.typed, args[4])
		}
		if args[0] == "paste-buffer" {
			if !slices.Contains(args, "-p") {
				t.Fatal("Codex needs a bracketed paste")
			}
			f.alive = false
		}
		return f.run(args...)
	}
	res := Watch(home, "codex-1a2b", "dashboard", "t.log", Job{Target: "codex", New: true, Mode: ModeAttended, PromptFile: prompt}, run, nil)
	if !slices.Equal(f.typed, []string{"Check the three branches."}) {
		t.Errorf("typed %q: want the prompt once, with no /goal, clock or report path", f.typed)
	}
	if res.Outcome != "done" {
		t.Errorf("outcome %q: %s", res.Outcome, res.Detail)
	}
	if !slices.Equal(f.keys, []string{"Enter"}) {
		t.Errorf("sent keys %q, want one submission", f.keys)
	}
}

func TestNewAttendedJobSnapshotsTheCardFlags(t *testing.T) {
	t.Parallel()
	home, cwd := t.TempDir(), t.TempDir()
	name, j, err := NewAttendedJob(home, cwd, "codex", "", []string{"--scope", "apps/web"}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(name, "codex-") || j.Task != "" || j.Mode != ModeAttended || !j.New {
		t.Fatalf("job %s = %+v; a blank card keeps a blank task, not its key", name, j)
	}
	if argv := j.RunArgv("/bin/proveo"); slices.Contains(argv, "--task") {
		t.Errorf("argv %q: a blank task passes no --task, so the sandbox is named <harness>-adhoc-<id>", argv)
	}
	var stored Job
	b, err := os.ReadFile(filepath.Join(home, "dashboard-jobs", name, "job.json"))
	if err != nil || json.Unmarshal(b, &stored) != nil || !slices.Equal(stored.Args, []string{"--scope", "apps/web"}) {
		t.Fatalf("job.json %s: %v", b, err)
	}
	argv := j.RunArgv("/bin/proveo")
	if cmd := sessionCommand(cwd, "t.log", "/bin/proveo", j); !strings.Contains(cmd, "PROVEO_SCHEDULE=attended ") {
		t.Errorf("session command %q does not mark the update offer as attended", cmd)
	}
	if !slices.Contains(argv, "--yes") || !slices.Contains(argv, "--new") || argv[len(argv)-1] != "apps/web" {
		t.Errorf("argv %q: the scheduled run replays the card with --yes and repeats the flags", argv)
	}
}

func TestCodexBrowserWaitsForTheConversationComposer(t *testing.T) {
	j := Job{Target: "codex-browser", Mode: ModeAttended}
	if j.paneReady("❯ ") || j.paneReady("› Ask Codex to do anything\n? for shortcuts") {
		t.Fatal("Codex browser accepted a non-conversation pane")
	}
	if !j.paneReady("› Ask Codex to do anything\n← for agents · ? for shortcuts") {
		t.Fatal("Codex browser did not recognize the conversation composer")
	}
}

func TestAStartedWatcherIsReaped(t *testing.T) {
	t.Parallel()
	c := exec.Command("sh", "-c", "exit 0")
	done, err := startReaped(c)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the exited watcher was never waited for, so it lingers as a zombie")
	}
	if c.ProcessState == nil || !c.ProcessState.Exited() {
		t.Errorf("process state %v", c.ProcessState)
	}
}

func TestCursorOpeningPromptWaitsForComposer(t *testing.T) {
	for _, target := range []string{"cursor", "cursor-browser"} {
		t.Run(target, func(t *testing.T) {
			job := Job{Target: target, Mode: ModeAttended}
			if job.paneReady("Cursor Agent\nTip: Cursor CLI is now Grok Build!") {
				t.Fatal("Cursor banner alone must not accept prompt input")
			}
			for _, composer := range []string{
				"Cursor Agent\n→ Plan, search, build anything\nAuto    Run Everything",
				"Cursor Agent\n❯ ",
			} {
				if !job.paneReady(composer) {
					t.Fatalf("did not recognize Cursor composer %q", composer)
				}
			}
		})
	}
}

func TestOpenCodeAndPiOpeningPromptReadiness(t *testing.T) {
	for _, tc := range []struct {
		target, startup, composer string
	}{
		{"opencode", "opencode 2.5.1 — starting", "┃  Ask anything… \"Fix a TODO in the codebase\""},
		{"opencode-browser", "opencode-browser 2.5.1 — starting", "┃  Ask anything… \"What is the tech stack?\""},
		{"pi", "Pi can explain its own features and look up its docs.", "───\n\n───\n/work (proveo/pi-fixture)\n0.0%/262k (auto)        kimi-k2.7-code"},
	} {
		t.Run(tc.target, func(t *testing.T) {
			job := Job{Target: tc.target, Mode: ModeAttended}
			if job.paneReady(tc.startup) || !job.paneReady(tc.composer) {
				t.Fatal("readiness must accept the composer and ignore the startup banner")
			}
			job.Ready = "CUSTOM_READY"
			if job.paneReady(tc.composer) || !job.paneReady("CUSTOM_READY") {
				t.Fatal("the configured readiness marker must override the harness default")
			}
		})
	}
}
