// SPEC: _spec/internal/dashboard/review-reports.puml
package reportdir

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/proveo-ca/proveo/internal/plantuml"
)

// Suffix names a review's report folder: <stamp>.report/ beside its transcript.
const Suffix = ".report"

// File is the manifest proveo writes into the folder; the agent's own copy is overwritten.
const File = "manifest.json"

// Diagrams is the folder the review's diagrams go in.
const Diagrams = "diagrams"

// Version is the manifest's schema.
const Version = 1

// Caps on what one check reads and runs.
const (
	maxDiagrams = 32
	maxBytes    = 256 << 10
	maxDepth    = 2
	budget      = 2 * time.Minute
)

// Pane is how the report pane can show a diagram.
const (
	PaneNative    = "native"    // proveo draws it (a WBS tree)
	PaneSketch    = "sketch"    // plantuml -tutxt drew it
	PaneNone      = "none"      // neither; Why says what stopped it
	PaneUnchecked = "unchecked" // no check ran: no plantuml, or the budget ran out
)

// Diagram is one checked diagram, its path relative to the folder.
type Diagram struct {
	Path string `json:"path"`
	Kind string `json:"kind"`
	Pane string `json:"pane"`
	Why  string `json:"why,omitempty"`
}

// Manifest is what the check found in a report folder.
type Manifest struct {
	Version  int       `json:"version"`
	Checked  time.Time `json:"checked"`
	Diagrams []Diagram `json:"diagrams"`
	Skipped  []string  `json:"skipped,omitempty"`
	Demo     *Demo     `json:"demo,omitempty"`
}

// IsFolder is true for a review's report folder.
func IsFolder(dir string) bool { return strings.HasSuffix(filepath.Clean(dir), Suffix) }

// run is plantuml.Run; tests replace it.
var run = plantuml.Run

// now is the check's clock; tests replace it.
var now = time.Now

// Check walks dir's diagrams, refuses unsafe ones, and runs the rest through plantuml -tutxt under the safe profile.
func Check(dir string) Manifest {
	m := Scan(dir)
	m.Demo = checkDemo(dir)
	deadline := now().Add(budget)
	for i := range m.Diagrams {
		d := &m.Diagrams[i]
		if now().After(deadline) {
			d.Pane, d.Why = PaneUnchecked, "the check ran out of time"
			continue
		}
		*d = check(dir, *d)
	}
	m.Checked = now().UTC()
	return m
}

func check(dir string, d Diagram) Diagram {
	path := filepath.Join(dir, filepath.FromSlash(d.Path))
	b, err := os.ReadFile(path)
	if err != nil {
		d.Pane, d.Why = PaneNone, err.Error()
		return d
	}
	src := string(b)
	d.Kind = plantuml.Kind(src)
	if why := plantuml.UnsafeWhy(src); why != "" {
		d.Pane, d.Why = PaneNone, why
		return d
	}
	folder := filepath.Dir(path)
	out, errOut, err := run(folder, src, "-tutxt", plantuml.SafeEnv(folder)...)
	switch {
	case err != nil && strings.Contains(err.Error(), "PATH"):
		d.Pane, d.Why = PaneUnchecked, err.Error()
		if d.Kind == "wbs" {
			d.Pane = PaneNative
		}
	case err != nil:
		d.Pane, d.Why = PaneNone, plantuml.Why(out, errOut, err)
	case d.Kind == "wbs":
		d.Pane = PaneNative
	default:
		d.Pane = PaneSketch
	}
	return d
}

// Scan lists dir's diagrams without checking them: the folder's root and diagrams/, regular files only.
func Scan(dir string) Manifest {
	m := Manifest{Version: Version}
	root := filepath.Clean(dir)
	_ = filepath.WalkDir(root, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		depth := strings.Count(rel, "/")
		if e.IsDir() {
			switch {
			case path == root:
				return nil
			case depth == 0 && rel == Diagrams, depth > 0 && depth <= maxDepth && strings.HasPrefix(rel, Diagrams+"/"):
				return nil
			}
			return fs.SkipDir
		}
		if !plantuml.IsDiagram(path) {
			return nil
		}
		info, err := e.Info()
		switch {
		case err != nil || !info.Mode().IsRegular():
			m.Skipped = append(m.Skipped, rel+": not a regular file")
		case info.Size() > maxBytes:
			m.Skipped = append(m.Skipped, rel+": over 256 KiB")
		case len(m.Diagrams) >= maxDiagrams:
			m.Skipped = append(m.Skipped, rel+": over 32 diagrams")
		default:
			m.Diagrams = append(m.Diagrams, Diagram{Path: rel, Kind: kindOf(path), Pane: PaneUnchecked})
		}
		return nil
	})
	slices.SortStableFunc(m.Diagrams, func(a, b Diagram) int { return strings.Compare(a.Path, b.Path) })
	return m
}

func kindOf(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return "unknown"
	}
	return plantuml.Kind(string(b))
}

// Write saves m as dir's manifest, replacing it whole.
func Write(dir string, m Manifest) error {
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".manifest-*.json")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(append(b, '\n')); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(dir, File))
}

// Read loads dir's manifest; a manifest from another schema or a symlinked one is an error.
func Read(dir string) (Manifest, error) {
	path := filepath.Join(dir, File)
	if info, err := os.Lstat(path); err != nil {
		return Manifest{}, err
	} else if !info.Mode().IsRegular() || info.Size() > maxBytes {
		return Manifest{}, errors.New("manifest.json is not a regular file under 256 KiB")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return Manifest{}, err
	}
	var m Manifest
	if err := json.Unmarshal(b, &m); err != nil {
		return Manifest{}, err
	}
	if m.Version != Version {
		return Manifest{}, errors.New("manifest.json has another schema")
	}
	m.Diagrams = slices.DeleteFunc(m.Diagrams, func(d Diagram) bool { return !Inside(d.Path) })
	return m, nil
}

// Inside is true for a slash path that names a diagram within the folder: relative, no "..", a diagram extension.
func Inside(rel string) bool {
	clean := filepath.ToSlash(filepath.Clean(filepath.FromSlash(rel)))
	return rel != "" && !filepath.IsAbs(filepath.FromSlash(rel)) && clean == rel && !strings.HasPrefix(clean, "../") &&
		clean != ".." && plantuml.IsDiagram(clean)
}

// Load is the folder's manifest when proveo wrote one, else an unchecked scan.
func Load(dir string) Manifest {
	if m, err := Read(dir); err == nil {
		return m
	}
	return Scan(dir)
}
