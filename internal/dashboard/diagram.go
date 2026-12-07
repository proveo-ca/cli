// SPEC: _spec/internal/dashboard/diagram-preview.puml, _spec/internal/dashboard/review-reports.puml
package dashboard

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/proveo-ca/proveo/internal/plantuml"
)

// isDiagram is true for the PlantUML sources the preview draws as a sketch.
func isDiagram(path string) bool { return plantuml.IsDiagram(path) }

type sketchEvent struct {
	request uint64
	path    string
	rows    []string
	note    string
	native  bool
}

type sketchResult struct {
	rows []string
	note string
}

var (
	sketchesMu sync.Mutex
	sketches   = map[string]sketchResult{}
	boldMarkup = regexp.MustCompile(`\*\*([^*]+)\*\*`)
)

// plantUML runs plantuml on src from dir with the given output flag and extra environment; tests replace it.
var plantUML = plantuml.Run

// sketch draws an opened diagram in the background: a WBS tree natively, the rest with `plantuml -tutxt`.
// A report-folder diagram runs only when its includes stay in its folder, under the safe profile.
func (m *dashModel) sketch(request uint64, d previewDoc) tea.Cmd {
	if !isDiagram(d.path) || d.raw == "" {
		return nil
	}
	path, src := d.path, d.raw
	if plantuml.Kind(src) == "wbs" {
		rows, note := drawWBS(parseWBS(src), m.glyphs), ""
		if len(rows) == 0 {
			note = "the tree has no nodes"
		}
		return func() tea.Msg {
			return sketchEvent{request: request, path: path, rows: rows, note: note, native: note == ""}
		}
	}
	dir, env := m.diagramDir(d.path), []string(nil)
	if d.host {
		if why := plantuml.UnsafeWhy(src); why != "" {
			return func() tea.Msg { return sketchEvent{request: request, path: path, note: why} }
		}
		dir = filepath.Dir(d.path)
		env = plantuml.SafeEnv(dir)
	}
	return func() tea.Msg {
		r := sketchOf(dir, src, env)
		return sketchEvent{request: request, path: path, rows: r.rows, note: r.note}
	}
}

func sketchOf(dir, src string, env []string) sketchResult {
	key := digestOf(dir + "\x00" + strings.Join(env, "\x00") + "\x00" + src)
	sketchesMu.Lock()
	r, ok := sketches[key]
	sketchesMu.Unlock()
	if ok {
		return r
	}
	out, errOut, err := plantUML(dir, src, "-tutxt", env...)
	if err != nil {
		r.note = whyNoSketch(out, errOut, err)
	} else {
		for _, line := range strings.Split(strings.TrimRight(cleanCode(string(out)), "\n "), "\n") {
			r.rows = append(r.rows, boldMarkup.ReplaceAllStringFunc(strings.TrimRight(line, " "), func(s string) string {
				text := strings.Trim(s, "*")
				return inkText.Bold(true).Render(text) + "    "
			}))
		}
	}
	sketchesMu.Lock()
	sketches[key] = r
	sketchesMu.Unlock()
	return r
}

// whyNoSketch names plantuml's complaint in one line: the source line it stopped at, the exception, or the error.
func whyNoSketch(out, errOut []byte, err error) string {
	return safeText(plantuml.Why(out, errOut, err))
}

// diagramDir is where a diagram's relative !include lines resolve: its folder in the task's checkout.
func (m *dashModel) diagramDir(path string) string {
	base := m.task().Repo
	if base == "" {
		base = m.CWD
	}
	if dir := filepath.Join(base, filepath.Dir(path)); dirExists(dir) {
		return dir
	}
	return base
}

func dirExists(dir string) bool {
	st, err := os.Stat(dir)
	return err == nil && st.IsDir()
}

func digestOf(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// openDiagram renders the open diagram as SVG and hands it to the OS viewer.
func (m *dashModel) openDiagram() tea.Cmd {
	d := m.previewDoc
	if !isDiagram(d.path) || d.raw == "" {
		return nil
	}
	dir, src, name := m.diagramDir(d.path), d.raw, strings.TrimSuffix(filepath.Base(d.path), filepath.Ext(d.path))
	var env []string
	if d.host {
		if why := plantuml.UnsafeWhy(src); why != "" {
			m.fail(errors.New(why))
			return nil
		}
		dir = filepath.Dir(d.path)
		env = plantuml.SafeEnv(dir)
	}
	opener := m.opener
	if opener == nil {
		opener = osOpen
	}
	m.say("Rendering " + filepath.Base(d.path) + " as SVG…")
	return func() tea.Msg {
		label := name + ".svg"
		out, errOut, err := plantUML(dir, src, "-tsvg", env...)
		if err != nil {
			return externalEvent{label: label, err: errors.New(whyNoSketch(out, errOut, err))}
		}
		file := filepath.Join(os.TempDir(), "proveo-diagrams", name+"-"+digestOf(src)[:8]+".svg")
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			return externalEvent{label: label, err: err}
		}
		if err := os.WriteFile(file, out, 0o600); err != nil {
			return externalEvent{label: label, err: err}
		}
		return externalEvent{label: label, err: opener(file)}
	}
}

// sketchLines is the sketch's rows [from, from+n), w cells wide.
func (d previewDoc) sketchLines(from, n, w int) []string {
	if d.sketch == nil {
		return []string{muted.Render("drawing a sketch with plantuml -tutxt…")}
	}
	var out []string
	for _, row := range d.sketch[min(from, len(d.sketch)):min(len(d.sketch), from+n)] {
		out = append(out, ansi.Truncate(row, max(1, w), "…"))
	}
	return out
}
