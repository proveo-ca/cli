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
	dir, launch := reviewFolderSession(t, dashboardTmux(t))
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
	sess := launch()
	keys := func(k ...string) {
		t.Helper()
		if err := sess.SendKeys(k...); err != nil {
			t.Fatal(err)
		}
	}
	waitDashboardPane(t, sess, "manifest.json")
	keys("Tab", "Down", "Right", "Enter")
	waitDashboardPane(t, sess, "wrote report.md")
	keys("Tab", "Up", "Up", "Enter")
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

func reviewFolderSession(t *testing.T, run schedule.TmuxRunner) (string, func() *schedule.TmuxSession) {
	t.Helper()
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
	return dir, func() *schedule.TmuxSession {
		result, _ := json.Marshal(schedule.Result{Job: name, Entry: "dashboard", Started: finished.Add(-10 * time.Minute), Finished: finished,
			Outcome: "done", Summary: "request changes", Report: filepath.Join(dir, "report.md")})
		writeFile(t, filepath.Join(schedule.LogDir(home, name), stamp+".json"), result)

		sess := schedule.NewTmux("reportfolder", run)
		err := sess.Start(160, 48, "env", "TERM=xterm-256color", "COLORTERM=truecolor", "NO_COLOR=0", "PROVEO_HOME="+home,
			"PROVEO_STATE_ROOT="+home, "PROVEO_SBX_STORAGE="+home, "LINEAR_API_KEY=",
			"PATH="+tools+string(os.PathListSeparator)+os.Getenv("PATH"), "sh", "-c", `cd "$1" && exec "$2"`, "sh", work, bin)
		if err != nil {
			t.Fatal(err)
		}
		waitDashboardPane(t, sess, "↵ report")
		return sess
	}
}

func reviewerExample(t *testing.T, language string) []byte {
	t.Helper()
	src, err := os.ReadFile("../defs/subagents/adversarial-reviewer.md")
	if err != nil {
		t.Fatal(err)
	}
	_, rest, found := strings.Cut(string(src), "```"+language+"\n")
	body, _, closed := strings.Cut(rest, "\n```")
	if !found || !closed {
		t.Fatalf("missing reviewer %s example", language)
	}
	return []byte(body + "\n")
}

func TestReviewDemoChaptersOnTmux(t *testing.T) {
	requireTmux(t)
	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " missing")
		}
	}
	tools := t.TempDir()
	played := filepath.Join(tools, "mpv.played")
	if err := os.WriteFile(filepath.Join(tools, "mpv"), []byte("#!/bin/sh\necho \"$@\" > \"$0.played\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", tools+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("KITTY_WINDOW_ID", "1")
	dir, launch := reviewFolderSession(t, dashboardTmux(t))
	demo := filepath.Join(dir, "demo")
	if err := os.MkdirAll(filepath.Join(demo, "pairs"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "report.md"), []byte("# Review of #12\n\nIncremental refresh preserves the existing totals.\n"))
	writeFile(t, filepath.Join(demo, "chapters.json"), reviewerExample(t, "json"))
	if err := os.MkdirAll(filepath.Join(dir, "diagrams"), 0700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "diagrams", "tree-cache.puml"), reviewerExample(t, "plantuml"))
	generate := func(args ...string) {
		t.Helper()
		cmd := exec.Command("ffmpeg", args...)
		cmd.Dir = demo
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	generate("-f", "lavfi", "-i", "color=c=0x172641:s=480x100:r=10:d=6", "-vf", "drawbox=x=14:y=12:w=122:h=12:c=0x89aaff:t=fill,drawbox=x=14:y=40:w=246:h=16:c=0x30c5ab:t=fill,drawbox=x=14:y=68:w=376:h=16:c=0xffbb56:t=fill:enable='gte(t,3.2)'", "-c:v", "mpeg4", "demo.mp4")
	generate("-i", "demo.mp4", "-vf", "fps=1/3,tile=2x1", "-frames:v", "1", "sheet.png")
	generate("-i", "demo.mp4", "-frames:v", "1", "pairs/totals.before.jpg")
	generate("-ss", "4", "-i", "demo.mp4", "-frames:v", "1", "pairs/totals.after.jpg")
	generate("-i", "pairs/totals.before.jpg", "-i", "pairs/totals.after.jpg", "-filter_complex", "blend=all_mode=difference", "-frames:v", "1", "pairs/totals.diff.jpg")
	m := reportdir.Check(dir)
	if len(m.Diagrams) != 1 || m.Diagrams[0].Pane != reportdir.PaneNative {
		t.Fatalf("reviewer tree: %+v", m.Diagrams)
	}
	if m.Demo == nil || m.Demo.Duration != 6 || m.Demo.FPS != 10 || len(m.Demo.Images) != 4 {
		t.Fatalf("demo: %+v", m.Demo)
	}
	if err := reportdir.Write(dir, m); err != nil {
		t.Fatal(err)
	}
	sess := launch()
	waitDashboardPane(t, sess, "tree-cache.puml")
	waitDashboardPane(t, sess, "totals.diff.jpg")
	waitDashboardPane(t, sess, "chapters.json")
	if err := sess.SendKeys("Enter"); err != nil {
		t.Fatal(err)
	}
	waitDashboardPane(t, sess, "sheet.png")
	if err := sess.SendKeys("p"); err != nil {
		t.Fatal(err)
	}
	waitDashboardPane(t, sess, "Refresh incremental data")
	if err := sess.SendKeys("Enter"); err != nil {
		t.Fatal(err)
	}
	waitDashboardPane(t, sess, "allow-passthrough on")
	got, err := os.ReadFile(played)
	if err != nil || strings.TrimSpace(string(got)) != "--start=3.2 "+filepath.Join(demo, "demo.mp4") {
		t.Fatalf("mpv args %q: %v", got, err)
	}
}

func TestKittyDiagramModalOnTmux(t *testing.T) {
	requireTmux(t)
	for _, tool := range []string{"plantuml", "kitten", "resvg"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " missing")
		}
	}
	t.Setenv("KITTY_WINDOW_ID", "1")
	run := dashboardTmux(t)
	dir, launch := reviewFolderSession(t, run)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "report.md"), []byte("# Review of #12\n\n[Collection](collection.puml)\n"))
	writeFile(t, filepath.Join(dir, "collection.puml"), []byte(folderFlow))
	sess := launch()
	keys := func(k ...string) {
		t.Helper()
		if err := sess.SendKeys(k...); err != nil {
			t.Fatal(err)
		}
	}
	keys("Enter")
	waitDashboardPane(t, sess, "Report folder")
	keys("n", "Enter")
	waitDashboardPane(t, sess, "wrote report.md")
	keys("z")
	waitDashboardPane(t, sess, "allow-passthrough on")
	if out, err := run("set-option", "-w", "allow-passthrough", "on"); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	keys("z")
	waitDashboardPane(t, sess, "\U0010eeee")
	keys("+")
	waitDashboardPane(t, sess, "2×  collection.puml")
	keys("Right", "+")
	if frame := waitDashboardPane(t, sess, "4×  collection.puml"); !strings.Contains(frame, "center ") || strings.Contains(frame, "center 50%, 50%") {
		t.Fatalf("right did not pan the diagram: %s", frame)
	}
	keys("0")
	waitDashboardPane(t, sess, "1×  collection.puml")
	keys("Escape")
	waitDashboardPane(t, sess, "wrote report.md")
	keys("Escape")
	waitDashboardPane(t, sess, "Report folder")
}
