//go:build e2e && !windows

// SPEC: _spec/internal/dashboard/review-reports.puml
package e2e

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/proveo-ca/proveo/internal/reportdir"
	"github.com/proveo-ca/proveo/internal/schedule"
)

const (
	folderTree = "@startwbs\n* internal/dashboard\n**[#d9f2e4] report_folder.go\n**[#fcefd4] report.go\n** diagrams\n***[#f7dcdc] old.go\n@endwbs\n"
	folderFlow = "@startuml\nparticipant agent\nparticipant gate\nagent -> gate : wrote report.md\ngate --> agent : manifest.json\n@enduml\n"
	folderNote = "@startuml\nparticipant agent\nagent -> gate : x\nnote over gate : crashes the sketch\n@enduml\n"
)

func TestAReviewFolderDrawsItsDiagramsInTheRightPaneOnTmux(t *testing.T) {
	requireTmux(t)
	if _, err := exec.LookPath("plantuml"); err != nil {
		t.Skip("plantuml not installed (mise use plantuml)")
	}
	bin := buildProveo(t)
	home, tools, work := t.TempDir(), t.TempDir(), t.TempDir()
	for name, body := range map[string]string{"gh": mergedPRGh, "sbx": reviewBaseSbx} {
		if err := os.WriteFile(filepath.Join(tools, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if out, err := exec.Command("git", "-C", work, "init", "-q", "-b", "main").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	name, _, err := schedule.NewReviewJob(home, work, "claudecode", "https://github.com/acme/app/pull/12", "Review #12: Snowflake incremental", "Review it.", "")
	if err != nil {
		t.Fatal(err)
	}
	finished := time.Now().Add(-time.Hour)
	stamp := finished.Format("20060102-150405")
	dir := filepath.Join(schedule.LogDir(home, name), stamp+reportdir.Suffix)
	for rel, body := range map[string]string{
		"report.md":                  "# Review of #12\n\nRESULT: request changes\n\nStart with the [tree](diagrams/tree-dash.puml).\n",
		"diagrams/tree-dash.puml":    folderTree,
		"diagrams/flow-collect.puml": folderFlow,
		"diagrams/flow-notes.puml":   folderNote,
	} {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		writeFile(t, p, []byte(body))
	}
	if err := reportdir.Write(dir, reportdir.Check(dir)); err != nil {
		t.Fatal(err)
	}
	m, err := reportdir.Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	panes := map[string]string{}
	for _, d := range m.Diagrams {
		panes[d.Path] = d.Pane + " " + d.Why
	}
	if !strings.HasPrefix(panes["diagrams/flow-collect.puml"], "sketch") || !strings.HasPrefix(panes["diagrams/tree-dash.puml"], "native") ||
		!strings.HasPrefix(panes["diagrams/flow-notes.puml"], "none plantuml crashed") {
		t.Fatalf("the real gate judged %v; want the sequence sketched, the tree native and the noted sequence failing", panes)
	}
	result, _ := json.Marshal(schedule.Result{Job: name, Entry: "dashboard", Started: finished.Add(-10 * time.Minute), Finished: finished,
		Outcome: "done", Summary: "request changes", Report: filepath.Join(dir, "report.md")})
	writeFile(t, filepath.Join(schedule.LogDir(home, name), stamp+".json"), result)

	sess := schedule.NewTmux("reportfolder", dashboardTmux(t))
	err = sess.Start(160, 48, "env", "TERM=xterm-256color", "COLORTERM=truecolor", "NO_COLOR=0", "PROVEO_HOME="+home,
		"PROVEO_STATE_ROOT="+home, "PROVEO_SBX_STORAGE="+home, "LINEAR_API_KEY=",
		"PATH="+tools+string(os.PathListSeparator)+os.Getenv("PATH"), "sh", "-c", `cd "$1" && exec "$2"`, "sh", work, bin)
	if err != nil {
		t.Fatal(err)
	}
	waitDashboardPane(t, sess, "↵ report")
	keys := func(k ...string) {
		t.Helper()
		if err := sess.SendKeys(k...); err != nil {
			t.Fatal(err)
		}
	}
	keys("Enter")
	frame := waitDashboardPane(t, sess, "Report folder")
	for _, want := range []string{"tree drawn by proveo", "sketch", "no pane view"} {
		if !strings.Contains(frame, want) {
			t.Errorf("the Report folder section lacks %q:\n%s", want, frame)
		}
	}

	keys("n", "Enter")
	frame = waitDashboardPane(t, sess, "drawn by proveo from @startwbs")
	for _, want := range []string{"├─ A report_folder.go", "├─ M report.go", "└─ D old.go"} {
		if !strings.Contains(frame, want) {
			t.Errorf("the right pane did not draw the change tree's %q:\n%s", want, frame)
		}
	}

	keys("Escape")
	waitDashboardPane(t, sess, "Report folder")
	keys("n", "Enter")
	frame = waitDashboardPane(t, sess, "wrote report.md")
	if !strings.Contains(frame, "sketch · plantuml -tutxt") {
		t.Errorf("the sequence diagram did not open as a plantuml sketch in the right pane:\n%s", frame)
	}
}
