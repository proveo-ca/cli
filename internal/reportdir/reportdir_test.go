// SPEC: _spec/internal/dashboard/review-reports.puml
package reportdir

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// folder is a report folder holding files, each path relative to it.
func folder(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "20261204-101500.000000000"+Suffix)
	for rel, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// fakePlantUML answers every run with fn and records each run's folder and environment.
func fakePlantUML(t *testing.T, fn func(src string) ([]byte, []byte, error)) *[][]string {
	t.Helper()
	was := run
	var calls [][]string
	run = func(dir, src, format string, env ...string) ([]byte, []byte, error) {
		calls = append(calls, append([]string{dir, format}, env...))
		return fn(src)
	}
	t.Cleanup(func() { run = was })
	return &calls
}

const (
	wbsTree  = "@startwbs\n* internal/dashboard\n**[#d9f2e4] report_folder.go\n@endwbs\n"
	sequence = "@startuml\nparticipant agent\nagent -> runner : report.md\n@enduml\n"
	noted    = "@startuml\nparticipant agent\nagent -> runner : x\nnote over runner : boom\n@enduml\n"
)

func TestCheckRecordsHowThePaneCanShowEachDiagram(t *testing.T) {
	dir := folder(t, map[string]string{
		"report.md":                  "# Review",
		"diagrams/tree-dash.puml":    wbsTree,
		"diagrams/flow-collect.puml": sequence,
		"diagrams/flow-notes.puml":   noted,
		"diagrams/leak.puml":         "@startuml\n!include ../../secrets.iuml\na -> b\n@enduml\n",
		"overview.puml":              "@startuml\ncomponent a\n@enduml\n",
		"index/src/pr/own.puml":      "@startuml\na -> b\n@enduml\n",
	})
	calls := fakePlantUML(t, func(src string) ([]byte, []byte, error) {
		if strings.Contains(src, "note over") {
			return nil, []byte("java.lang.UnsupportedOperationException: net.sourceforge.plantuml.sequencediagram.teoz.NoteTile"), errors.New("exit status 1")
		}
		return []byte("sketch"), nil, nil
	})
	m := Check(dir)
	got := map[string]Diagram{}
	for _, d := range m.Diagrams {
		got[d.Path] = d
	}
	want := map[string]Diagram{
		"diagrams/tree-dash.puml":    {Kind: "wbs", Pane: PaneNative},
		"diagrams/flow-collect.puml": {Kind: "sequence", Pane: PaneSketch},
		"diagrams/flow-notes.puml":   {Kind: "sequence", Pane: PaneNone, Why: "plantuml crashed: UnsupportedOperationException in NoteTile"},
		"diagrams/leak.puml":         {Kind: "uml", Pane: PaneNone, Why: "unsafe at line 2: !include ../../secrets.iuml reaches outside the folder"},
		"overview.puml":              {Kind: "component", Pane: PaneSketch},
	}
	if len(got) != len(want) {
		t.Fatalf("diagrams = %+v; want exactly %d (index/src is the PR's own tree, never the report's)", m.Diagrams, len(want))
	}
	for path, w := range want {
		d := got[path]
		if d.Kind != w.Kind || d.Pane != w.Pane || d.Why != w.Why {
			t.Errorf("%s = %+v, want kind %q pane %q why %q", path, d, w.Kind, w.Pane, w.Why)
		}
	}
	if len(*calls) != 4 {
		t.Errorf("plantuml ran %d times; the unsafe diagram must never reach it", len(*calls))
	}
	for _, c := range *calls {
		env := strings.Join(c[2:], " ")
		if c[1] != "-tutxt" || !strings.Contains(env, "PLANTUML_SECURITY_PROFILE=ALLOWLIST") || !strings.Contains(env, "plantuml.include.path="+c[0]) {
			t.Errorf("plantuml ran as %q: every run is -tutxt under the ALLOWLIST profile, confined to the diagram's folder", c)
		}
	}
}

func TestScanSkipsSymlinksAndOversizedFiles(t *testing.T) {
	t.Parallel()
	dir := folder(t, map[string]string{"diagrams/big.puml": "@startuml\n" + strings.Repeat("a -> b\n", 40000) + "@enduml\n"})
	outside := filepath.Join(t.TempDir(), "host.puml")
	if err := os.WriteFile(outside, []byte("@startuml\na -> b\n@enduml\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "diagrams", "link.puml")); err != nil {
		t.Fatal(err)
	}
	m := Scan(dir)
	if len(m.Diagrams) != 0 {
		t.Errorf("diagrams = %+v; a symlink and an oversized file are never read", m.Diagrams)
	}
	if s := strings.Join(m.Skipped, "|"); !strings.Contains(s, "diagrams/link.puml: not a regular file") || !strings.Contains(s, "diagrams/big.puml: over 256 KiB") {
		t.Errorf("skipped = %q", m.Skipped)
	}
}

func TestPlantUMLMissingLeavesWBSNativeAndTheRestUnchecked(t *testing.T) {
	dir := folder(t, map[string]string{"diagrams/tree.puml": wbsTree, "diagrams/flow.puml": sequence})
	fakePlantUML(t, func(string) ([]byte, []byte, error) { return nil, nil, errors.New("plantuml is not on PATH") })
	m := Check(dir)
	for _, d := range m.Diagrams {
		want := PaneUnchecked
		if d.Kind == "wbs" {
			want = PaneNative
		}
		if d.Pane != want || d.Why != "plantuml is not on PATH" {
			t.Errorf("%s = %+v, want pane %q and why naming the missing plantuml", d.Path, d, want)
		}
	}
}

func TestCheckStopsAtItsBudget(t *testing.T) {
	dir := folder(t, map[string]string{"diagrams/a.puml": sequence, "diagrams/b.puml": sequence})
	fakePlantUML(t, func(string) ([]byte, []byte, error) { return []byte("ok"), nil, nil })
	was := now
	clock := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	now = func() time.Time { clock = clock.Add(budget); return clock }
	t.Cleanup(func() { now = was })
	m := Check(dir)
	if m.Diagrams[1].Pane != PaneUnchecked || m.Diagrams[1].Why != "the check ran out of time" {
		t.Errorf("past the budget = %+v", m.Diagrams[1])
	}
}

func TestWriteThenReadRoundTripsAndDropsPathsOutsideTheFolder(t *testing.T) {
	t.Parallel()
	dir := folder(t, map[string]string{"report.md": "# Review"})
	m := Manifest{Version: Version, Checked: time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC), Diagrams: []Diagram{
		{Path: "diagrams/tree.puml", Kind: "wbs", Pane: PaneNative},
		{Path: "../../../etc/hosts.puml", Pane: PaneSketch},
		{Path: "/etc/hosts.puml", Pane: PaneSketch},
		{Path: "diagrams/./x.puml", Pane: PaneSketch},
		{Path: "report.md", Pane: PaneSketch},
	}}
	if err := Write(dir, m); err != nil {
		t.Fatal(err)
	}
	got, err := Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Diagrams) != 1 || got.Diagrams[0].Path != "diagrams/tree.puml" || !got.Checked.Equal(m.Checked) {
		t.Errorf("read back %+v; only the diagram inside the folder survives", got)
	}
	if err := os.WriteFile(filepath.Join(dir, File), []byte(`{"version":9}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(dir); err == nil {
		t.Error("a manifest from another schema must not load")
	}
}

func TestLoadFallsBackToAnUncheckedScan(t *testing.T) {
	t.Parallel()
	dir := folder(t, map[string]string{"diagrams/flow.puml": sequence})
	m := Load(dir)
	if len(m.Diagrams) != 1 || m.Diagrams[0].Pane != PaneUnchecked || !m.Checked.IsZero() {
		t.Errorf("Load without a manifest = %+v", m)
	}
	if !IsFolder(dir) || IsFolder(filepath.Dir(dir)) {
		t.Error("IsFolder must name the <stamp>.report folder only")
	}
}
