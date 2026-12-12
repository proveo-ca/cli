// SPEC: _spec/internal/dashboard/review-reports.puml
package dashboard

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/proveo-ca/proveo/internal/reportdir"
)

// maxHostDiagram caps what a report-folder diagram preview reads.
const maxHostDiagram = 256 << 10

var folderLink = regexp.MustCompile(`!?\[([^\]]*)\]\(([^)\s]+)\)`)

// diagramLinks are the report's Markdown links to diagrams in its own folder.
func (r *reportDoc) diagramLinks() []reportRef {
	if r.folder == "" {
		return nil
	}
	var refs []reportRef
	for _, m := range folderLink.FindAllStringSubmatchIndex(r.source, -1) {
		label, rel := r.source[m[2]:m[3]], strings.TrimPrefix(r.source[m[4]:m[5]], "./")
		if !reportdir.Inside(rel) {
			continue
		}
		if path := folderFile(r.folder, rel); path != "" {
			refs = append(refs, reportRef{label: firstNonEmpty(label, rel), path: path, diagram: true, pos: m[2], row: -1})
		}
	}
	return refs
}

// folderFile is rel's absolute path in the folder when it is a regular file there, else "".
func folderFile(folder, rel string) string {
	p := filepath.Join(folder, filepath.FromSlash(rel))
	if st, err := os.Lstat(p); err != nil || !st.Mode().IsRegular() {
		return ""
	}
	return p
}

// folderSection is the "Report folder" Markdown appended under the report, starting at offset in the
// rendered source, and a reference for each diagram the pane can open.
func (r *reportDoc) folderSection(offset int) (string, []reportRef) {
	if r.folder == "" {
		return "", nil
	}
	m := r.manifest
	var b strings.Builder
	var refs []reportRef
	b.WriteString("\n\n---\n\n## Report folder\n\n")
	switch {
	case len(m.Diagrams) == 0 && len(m.Skipped) == 0:
		b.WriteString("No diagrams in `diagrams/`.\n")
	case m.Checked.IsZero():
		b.WriteString("**Diagrams** · not checked yet\n\n")
	default:
		fmt.Fprintf(&b, "**Diagrams** · checked %s\n\n", m.Checked.Local().Format("Jan 2 15:04"))
	}
	for _, d := range m.Diagrams {
		path := folderFile(r.folder, d.Path)
		b.WriteString("- ")
		at := offset + b.Len()
		fmt.Fprintf(&b, "`%s` · %s · %s\n", inCode(d.Path), plainMD(d.Kind), paneLabel(d))
		if path != "" {
			refs = append(refs, reportRef{label: d.Path, path: path, diagram: true, pos: at, row: -1})
		}
	}
	for _, s := range m.Skipped {
		fmt.Fprintf(&b, "- skipped: %s\n", plainMD(s))
	}
	r.appendDemo(&b, offset, &refs)
	return b.String(), refs
}

// paneLabel says how the pane shows a diagram, and why not when it cannot.
func paneLabel(d reportdir.Diagram) string {
	switch d.Pane {
	case reportdir.PaneNative:
		return "tree drawn by proveo"
	case reportdir.PaneSketch:
		return "sketch"
	case reportdir.PaneNone:
		return "**no pane view**: " + plainMD(d.Why)
	}
	if d.Why != "" {
		return "unchecked: " + plainMD(d.Why)
	}
	return "unchecked"
}

// inCode is agent-written text made safe for the terminal and for a Markdown code span.
func inCode(s string) string { return strings.NewReplacer("`", "'", "\n", " ").Replace(safeText(s)) }

// plainMD is agent-written text made safe for the terminal, its Markdown characters escaped.
func plainMD(s string) string {
	return mdSpecial.ReplaceAllString(strings.ReplaceAll(safeText(s), "\n", " "), `\$0`)
}

var mdSpecial = regexp.MustCompile("[\\\\`*_\\[\\]<>#|~]")

// openHostFile previews a local report artifact.
func (m *dashModel) openHostFile(path string) tea.Cmd {
	st, err := os.Lstat(path)
	switch {
	case err != nil:
		m.fail(err)
		return nil
	case !st.Mode().IsRegular() || (isDiagram(path) && st.Size() > maxHostDiagram):
		m.fail(errors.New(filepath.Base(path) + " is not a regular file under 256 KiB"))
		return nil
	}
	root, err := os.OpenRoot(filepath.Dir(m.task().Report))
	if err != nil {
		m.fail(err)
		return nil
	}
	defer func() { _ = root.Close() }()
	rel, err := filepath.Rel(root.Name(), path)
	if err != nil {
		m.fail(err)
		return nil
	}
	f, err := root.Open(rel)
	if err != nil {
		m.fail(err)
		return nil
	}
	defer f.Close()
	limit := sideCap
	if isDiagram(path) {
		limit = maxHostDiagram
	}
	b, err := io.ReadAll(io.LimitReader(f, int64(limit+1)))
	if err != nil {
		m.fail(err)
		return nil
	}
	body := string(b[:min(len(b), limit)])
	doc := newPreviewDoc(path, Sides{Before: body, After: body, Truncated: len(b) > limit})
	tree := m.fileTree()
	tree.at = path
	for p := filepath.Dir(path); ; p = filepath.Dir(p) {
		tree.open[p] = true
		if p == root.Name() || p == filepath.Dir(p) {
			break
		}
	}
	doc.host = true
	m.previewRequest++
	m.preview, m.patch, m.previewScroll, m.focus, m.details, m.diagramSource = true, false, 0, 2, false, false
	m.previewPath, m.previewDoc = path, doc
	return m.sketch(m.previewRequest, doc)
}

func reportTree(file string) *treeNode {
	main := &treeNode{name: "report.md", path: file, report: true}
	dir := filepath.Dir(file)
	if !reportdir.IsFolder(dir) {
		return main
	}
	root := &treeNode{name: "Report", path: dir, dir: true, artifact: ".", children: []*treeNode{main}}
	main.artifact = main.name
	dirs := map[string]*treeNode{dir: root}
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == dir || p == file || !d.IsDir() && !d.Type().IsRegular() {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		n := &treeNode{name: d.Name(), path: p, dir: d.IsDir(), artifact: filepath.ToSlash(rel)}
		parent := dirs[filepath.Dir(p)]
		parent.children = append(parent.children, n)
		if n.dir {
			dirs[p] = n
		}
		return nil
	})
	tally(root)
	compact(root)
	return root
}

func (m *dashModel) openArtifact(n *treeNode) tea.Cmd {
	dir := filepath.Dir(m.task().Report)
	for p := filepath.Dir(n.path); p != dir; p = filepath.Dir(p) {
		if st, err := os.Lstat(p); err != nil || !st.IsDir() || p == filepath.Dir(p) {
			m.fail(errors.New("report folder unavailable"))
			return nil
		}
	}
	if folderFile(dir, n.artifact) == "" {
		m.fail(errors.New("report file unavailable"))
		return nil
	}
	if n.artifact == reportdir.Video {
		return m.playChapter(&reportDoc{folder: dir, manifest: reportdir.Load(dir)}, 0)
	}
	if img := localImage(dir, n.artifact); img != "" {
		return m.openExternal(img, n.name)
	}
	return m.openHostFile(n.path)
}
