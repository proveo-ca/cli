// SPEC: _spec/internal/dashboard/review-reports.puml
package dashboard

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/proveo-ca/proveo/internal/plantuml"
	"github.com/proveo-ca/proveo/internal/reportdir"
)

const folderReport = "# Review of #12\n\nRESULT: request changes\n\nThe flow: [collect](diagrams/flow-collect.puml).\n\n" +
	"Escape attempt: [leak](../../etc/x.puml).\n"

// folderModel is the sample dashboard with an ended review whose report sits in a checked report folder.
func folderModel(t *testing.T) (*dashModel, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "20261204-101500.000000000.report")
	files := map[string]string{
		"report.md":                  folderReport,
		"diagrams/tree-dash.puml":    changeTree,
		"diagrams/flow-collect.puml": "@startuml\nparticipant agent\nagent -> runner : report.md\n@enduml\n",
		"diagrams/flow-notes.puml":   "@startuml\nparticipant a\na -> b : x\nnote over b : boom\n@enduml\n",
	}
	for rel, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	err := reportdir.Write(dir, reportdir.Manifest{Version: reportdir.Version, Checked: time.Date(2026, 12, 4, 10, 15, 0, 0, time.Local),
		Diagrams: []reportdir.Diagram{
			{Path: "diagrams/flow-collect.puml", Kind: "sequence", Pane: reportdir.PaneSketch},
			{Path: "diagrams/flow-notes.puml", Kind: "sequence", Pane: reportdir.PaneNone, Why: "plantuml crashed: UnsupportedOperationException in NoteTile"},
			{Path: "diagrams/tree-dash.puml", Kind: "wbs", Pane: reportdir.PaneNative},
		}})
	if err != nil {
		t.Fatal(err)
	}
	m, ended := endedModel(t)
	ended.Outcome, ended.Report, ended.Agent = "done", filepath.Join(dir, "report.md"), "claudecode"
	m.tree = nil
	return m, dir
}

func TestAReviewFolderListsItsDiagramsUnderTheReport(t *testing.T) {
	m, _ := folderModel(t)
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.report == nil {
		t.Fatal("enter did not open the report")
	}
	pane := strings.Join(strings.Fields(ansi.Strip(strings.Join(m.renderReport(110, 80), "\n"))), " ")
	for _, want := range []string{
		"report.md · report · 4 references",
		"Report folder",
		"Diagrams · checked Dec 4 10:15",
		"diagrams/flow-collect.puml · sequence · sketch",
		"diagrams/flow-notes.puml · sequence · no pane view: plantuml crashed: UnsupportedOperationException in NoteTile",
		"diagrams/tree-dash.puml · wbs · tree drawn by proveo",
	} {
		if !strings.Contains(pane, want) {
			t.Errorf("the report pane lacks %q:\n%s", want, pane)
		}
	}
	for _, ref := range m.report.refs {
		if strings.Contains(ref.path, "etc") {
			t.Errorf("a link out of the folder became a reference: %+v", ref)
		}
	}
	if b, _ := os.ReadFile(m.report.file); m.report.source != string(b) {
		t.Error("Y must copy the report as written, without the generated section")
	}
}

func TestEnterOnAFolderDiagramDrawsItAndEscReturnsToTheReport(t *testing.T) {
	calls := fakePlantUML(t, func(string) ([]byte, []byte, error) {
		return []byte("┌─────┐\n│agent│\n└─────┘\n"), nil, nil
	})
	m, dir := folderModel(t)
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m.renderReport(110, 80)
	open := func(rel string) {
		t.Helper()
		for i, ref := range m.report.refs {
			if ref.diagram && ref.path == filepath.Join(dir, filepath.FromSlash(rel)) {
				m.reportAt = i
				_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
				if cmd != nil {
					m.Update(cmd())
				}
				return
			}
		}
		t.Fatalf("no reference opens %s: %+v", rel, m.report.refs)
	}

	open("diagrams/tree-dash.puml")
	view := ansi.Strip(strings.Join(m.renderPreview(100, 20), "\n"))
	for _, want := range []string{"tree · drawn by proveo from @startwbs", "├─ A report_folder.go", "│  └─ D old.go"} {
		if !strings.Contains(view, want) {
			t.Errorf("the tree preview lacks %q:\n%s", want, view)
		}
	}
	if len(*calls) != 0 {
		t.Errorf("plantuml ran %d times; a WBS tree is drawn by proveo", len(*calls))
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.preview || m.report == nil || m.focus != 2 {
		t.Errorf("esc from a folder diagram did not return to the report: preview %v focus %d", m.preview, m.focus)
	}

	open("diagrams/flow-collect.puml")
	if view := ansi.Strip(strings.Join(m.renderPreview(100, 20), "\n")); !strings.Contains(view, "│agent│") {
		t.Errorf("the sequence diagram did not show its sketch:\n%s", view)
	}
	if len(*calls) != 1 || (*calls)[0] != "-tutxt" {
		t.Errorf("plantuml calls = %q", *calls)
	}
}

func TestAnUnsafeFolderDiagramNeverReachesPlantUML(t *testing.T) {
	calls := fakePlantUML(t, func(string) ([]byte, []byte, error) { return nil, nil, errors.New("must not run") })
	m, dir := folderModel(t)
	path := filepath.Join(dir, "diagrams", "flow-collect.puml")
	if err := os.WriteFile(path, []byte("@startuml\n!include https://example.com/x.puml\na -> b\n@enduml\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if cmd := m.openHostFile(path); cmd != nil {
		m.Update(cmd())
	}
	if !strings.Contains(m.previewDoc.sketchNote, "unsafe at line 2: !include https://example.com/x.puml reaches outside the folder") {
		t.Errorf("sketch note = %q", m.previewDoc.sketchNote)
	}
	m.diagramSource = false
	if cmd := m.openDiagram(); cmd != nil {
		m.Update(cmd())
	}
	if len(*calls) != 0 {
		t.Errorf("plantuml ran %d times on a diagram that includes a foreign URL", len(*calls))
	}
	link := filepath.Join(dir, "diagrams", "link.puml")
	if err := os.Symlink("/etc/hosts", link); err != nil {
		t.Fatal(err)
	}
	if m.openHostFile(link) != nil {
		t.Error("a symlinked diagram opened; the folder's files are read only as regular files")
	}
}

func TestTheReviewPromptAsksForTheDiagramsThePaneDraws(t *testing.T) {
	t.Parallel()
	prompt := renderReviewPrompt(defaultReviewTemplates[0], ReviewRequest{Number: 12, URL: "https://github.com/acme/app/pull/12"}, "")
	for colour, status := range wbsStatus {
		if !strings.Contains(prompt, "[#"+colour+"]") {
			t.Errorf("the prompt never names %s, the colour the tree draws as %c", colour, status)
		}
	}
	for _, want := range []string{"adversarial-reviewer", "host browser or terminal", "report.md", "RESULT:", "manifest.json", "diagrams/", "@startwbs", "no `note`", plantuml.IdentityURL, "%getenv"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("the review prompt lacks %q", want)
		}
	}
}

func TestReportTreeKeepsArtifactsSeparateFromSource(t *testing.T) {
	m, dir := folderModel(t)
	nested := filepath.Join(dir, "extra", "data")
	if err := os.MkdirAll(nested, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "empty"), 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(nested, "result.json")
	if err := os.WriteFile(path, []byte(`{"answer":42}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(nested, filepath.Join(dir, "linked")); err != nil {
		t.Fatal(err)
	}
	m.changes = []Change{{Path: "manifest.json", Kind: "M"}}
	tree := m.fileTree()
	tree.closed = true
	pane := func() string { return ansi.Strip(strings.Join(m.renderFiles(90, 40), "\n")) }
	view := pane()
	for _, name := range []string{"Report", "report.md", "empty", "extra/data", "result.json", "diagrams", "tree-dash.puml"} {
		if !strings.Contains(view, name) {
			t.Fatalf("missing %s:\n%s", name, view)
		}
	}
	if strings.Count(view, "manifest.json") != 2 || strings.Contains(view, "linked") || tree.resolve("manifest.json") != "manifest.json" || tree.resolve("result.json") != "" || tree.root.files != 1 {
		t.Fatal(view)
	}
	if !tree.selected().report {
		t.Fatal("report.md should be selected first")
	}
	tree.fold()
	m.treeEnter()
	if rows := tree.rows(); len(rows) != 2 || rows[0].open || rows[1].node.path != "manifest.json" {
		t.Fatal(pane())
	}
	tree.move(1)
	tree.filter = "extra/result"
	tree.refilter()
	if tree.selected() == nil || tree.selected().path != path {
		t.Fatal(pane())
	}
	tree.flat = true
	if view := pane(); !strings.Contains(view, "Report/extra/data/result.json") || strings.Contains(view, dir) {
		t.Fatal(view)
	}
	if cmd := m.treeEnter(); cmd != nil || !m.previewDoc.host || m.previewPath != path || len(m.previewDoc.after) == 0 {
		t.Fatalf("local preview %q", m.previewPath)
	}
	tree.filter = ""
	tree.flat = false
	if n := tree.step(1); n == nil || n.artifact != "manifest.json" {
		t.Fatal(pane())
	}
	if cmd := m.openFile(); cmd != nil || m.previewPath != filepath.Join(dir, "manifest.json") {
		t.Fatal("opened source instead of artifact")
	}
	if !tree.reveal("manifest.json") || tree.selected().artifact != "" {
		t.Fatal("source reveal selected report artifact")
	}
}
