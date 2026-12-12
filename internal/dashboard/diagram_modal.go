// SPEC: _spec/internal/dashboard/diagram-preview.puml
package dashboard

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/creack/pty"
	"golang.org/x/term"

	"github.com/proveo-ca/proveo/internal/plantuml"
)

type diagramImage struct {
	request uint64
	path    string
	svg     diagramSVG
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
	if _, err := exec.LookPath("resvg"); err != nil {
		m.say("Install resvg for diagram zoom · s source · o SVG")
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
		data, stderr, err := plantUML(dir, d.raw, "-tsvg", plantuml.SafeEnv(dir)...)
		var svg diagramSVG
		if err != nil {
			err = errors.New(whyNoSketch(data, stderr, err))
		} else {
			svg, err = parseDiagramSVG(data)
		}
		return diagramImage{request, d.path, svg, err}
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
	d := &diagramModal{svg: img.svg, title: safeText(filepath.Base(img.path)), cols: m.width, rows: m.height}
	return tea.Exec(d, func(err error) tea.Msg { return resultEvent{err: err} })
}

type diagramModal struct {
	svg         diagramSVG
	title       string
	cols, rows  int
	in          io.Reader
	out, stderr io.Writer
}

func (d *diagramModal) SetStdin(r io.Reader)  { d.in = r }
func (d *diagramModal) SetStdout(w io.Writer) { d.out = w }
func (d *diagramModal) SetStderr(w io.Writer) { d.stderr = w }

func (d *diagramModal) dimensions() (int, int) {
	cw, ch := 10., 20.
	if f, ok := d.in.(*os.File); ok {
		if size, err := pty.GetsizeFull(f); err == nil && size.Cols > 0 && size.Rows > 0 {
			d.cols, d.rows = int(size.Cols), int(size.Rows)
			if size.X > 0 && size.Y > 0 {
				cw, ch = float64(size.X)/float64(d.cols), float64(size.Y)/float64(d.rows)
			}
		}
	}
	w, h := float64(max(1, d.cols-4))*cw, float64(max(1, d.rows-4))*ch
	scale := min(2., 3200/w, 2000/h)
	return max(1, int(w*scale)), max(1, int(h*scale))
}

func (d *diagramModal) draw(v diagramViewport, w, h, id int) error {
	if d.cols < 28 || d.rows < 8 {
		return errors.New("enlarge the pane for diagram zoom")
	}
	data, err := d.svg.raster(v.visible(d.svg.bounds, w, h), w, h)
	if err != nil {
		return err
	}
	args := []string{"icat", "--stdin=yes", "--transfer-mode=stream", "--scale-up", fmt.Sprintf("--image-id=%d", id), fmt.Sprintf("--place=%dx%d@2x2", d.cols-4, d.rows-4)}
	if os.Getenv("TMUX") != "" {
		args = append(args, "--passthrough=tmux")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "kitten", args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = bytes.NewReader(data), d.out, d.stderr
	title := fmt.Sprintf("%d×  %s", v.zoom, d.title)
	if v.zoom > 1 {
		title += fmt.Sprintf("   center %.0f%%, %.0f%%", v.cx*100, v.cy*100)
	}
	hint := "Esc back   +/− zoom   0 fit   arrows or hjkl pan"
	_, _ = io.WriteString(d.out, ansi.EraseEntireScreen+ansi.CursorHomePosition+"  "+brand.Bold(true).Render(ansi.Truncate(title, d.cols-4, "…"))+ansi.CursorPosition(3, d.rows-1)+muted.Render(ansi.Truncate(hint, d.cols-4, "…")))
	return cmd.Run()
}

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
	id := 1 + rand.IntN(0xffffff)
	remove := fmt.Sprintf("\x1b_Ga=d,d=I,i=%d,q=2\x1b\\", id)
	if os.Getenv("TMUX") != "" {
		remove = ansi.TmuxPassthrough(remove)
	}
	_, _ = io.WriteString(d.out, ansi.SetModeAltScreenSaveCursor+ansi.HideCursor)
	defer func() { _, _ = io.WriteString(d.out, remove+ansi.ShowCursor+ansi.ResetModeAltScreenSaveCursor) }()
	v := fitDiagram()
	w, h := d.dimensions()
	var keys [256]byte
	for {
		if err := d.draw(v, w, h, id); err != nil {
			return err
		}
		last := v
		oldW, oldH := w, h
		for last == v && oldW == w && oldH == h {
			n, err := d.in.Read(keys[:])
			if err != nil {
				return err
			}
			w, h = d.dimensions()
			if v.keys(keys[:n], d.svg.bounds, w, h) {
				return nil
			}
		}
	}
}

// keys applies a batch of terminal input and reports whether to close.
func (v *diagramViewport) keys(buf []byte, b svgBox, w, h int) bool {
	var decoder uv.EventDecoder
	for len(buf) > 0 {
		used, event := decoder.Decode(buf)
		if used <= 0 {
			break
		}
		buf = buf[used:]
		key, ok := event.(uv.KeyPressEvent)
		if !ok {
			continue
		}
		switch key.String() {
		case "esc", "enter", "q", "ctrl+c":
			return true
		default:
			v.move(key.String(), b, w, h)
		}
	}
	return false
}
