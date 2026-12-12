// SPEC: _spec/internal/dashboard/diagram-preview.puml
package dashboard

import (
	"bytes"
	"errors"
	"fmt"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"golang.org/x/term"

	"github.com/proveo-ca/proveo/internal/plantuml"
)

type diagramImage struct {
	request uint64
	path    string
	data    []byte
	err     error
}

func (m *dashModel) zoomDiagram() tea.Cmd {
	d := m.previewDoc
	if !isDiagram(d.path) || d.raw == "" {
		return nil
	}
	if graphicsMode(os.Getenv) != "kitty" {
		m.say("Diagram zoom needs a Kitty graphics terminal · s source · o SVG")
		return nil
	}
	if os.Getenv("TMUX") != "" && !passthrough() {
		m.say("Diagram zoom needs tmux 3.3+ and allow-passthrough on")
		return nil
	}
	if _, err := exec.LookPath("kitten"); err != nil {
		m.say("Install kitten for diagram zoom · s source · o SVG")
		return nil
	}
	if why := plantuml.UnsafeWhy(d.raw); why != "" {
		m.fail(errors.New(why))
		return nil
	}
	dir := m.diagramDir(d.path)
	if d.host {
		dir = filepath.Dir(d.path)
	}
	request := m.previewRequest
	m.say("Rendering " + safeText(filepath.Base(d.path)) + "…")
	return func() tea.Msg {
		data, stderr, err := plantUML(dir, d.raw, "-tpng", plantuml.SafeEnv(dir)...)
		if err != nil {
			err = errors.New(whyNoSketch(data, stderr, err))
		} else if _, err = png.DecodeConfig(bytes.NewReader(data)); err != nil {
			err = fmt.Errorf("invalid diagram PNG: %w", err)
		}
		return diagramImage{request, d.path, data, err}
	}
}

func (m *dashModel) showDiagram(img diagramImage) tea.Cmd {
	if !m.preview || m.focus != 2 || img.request != m.previewRequest || m.previewDoc.path != img.path {
		return nil
	}
	if img.err != nil {
		m.fail(img.err)
		return nil
	}
	if m.width < 28 || m.height < 8 {
		m.say("Enlarge the pane for diagram zoom")
		return nil
	}
	args := []string{"icat", "--stdin=yes", "--transfer-mode=stream", "--scale-up", fmt.Sprintf("--place=%dx%d@2x2", m.width-4, m.height-4)}
	if os.Getenv("TMUX") != "" {
		args = append(args, "--passthrough=tmux")
	}
	cmd := exec.Command("kitten", args...)
	cmd.Stdin = bytes.NewReader(img.data)
	title := ansi.Truncate(safeText(filepath.Base(img.path)), m.width-4, "…")
	card := "  " + brand.Bold(true).Render(title) + ansi.CursorPosition(3, m.height-1) + muted.Render("Esc · return to preview")
	return tea.Exec(&diagramModal{cmd: cmd, card: card}, func(err error) tea.Msg { return resultEvent{err: err} })
}

type diagramModal struct {
	cmd  *exec.Cmd
	card string
	in   io.Reader
}

func (d *diagramModal) SetStdin(r io.Reader)  { d.in = r }
func (d *diagramModal) SetStdout(w io.Writer) { d.cmd.Stdout = w }
func (d *diagramModal) SetStderr(w io.Writer) { d.cmd.Stderr = w }

func (d *diagramModal) Run() error {
	input, ok := d.in.(interface{ Fd() uintptr })
	if !ok {
		return errors.New("diagram zoom needs a terminal")
	}
	fd := int(input.Fd())
	state, err := term.MakeRaw(fd)
	if err != nil {
		return err
	}
	defer func() { _ = term.Restore(fd, state) }()
	out := d.cmd.Stdout
	_, _ = io.WriteString(out, ansi.SetModeAltScreenSaveCursor+ansi.HideCursor+ansi.EraseEntireScreen+ansi.CursorHomePosition+d.card)
	defer func() { _, _ = io.WriteString(out, ansi.ShowCursor+ansi.ResetModeAltScreenSaveCursor) }()
	if err := d.cmd.Run(); err != nil {
		return err
	}
	var keys [64]byte
	for {
		n, err := d.in.Read(keys[:])
		if err != nil {
			return err
		}
		if bytes.ContainsAny(keys[:n], "\x1b\r\nq\x03") {
			return nil
		}
	}
}
