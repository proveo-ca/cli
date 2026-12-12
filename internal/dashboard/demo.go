// SPEC: _spec/internal/dashboard/review-reports.puml
package dashboard

import (
	"context"
	"fmt"
	"math"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/proveo-ca/proveo/internal/reportdir"
)

func (r *reportDoc) appendDemo(b *strings.Builder, offset int, refs *[]reportRef) {
	d := r.manifest.Demo
	if d == nil {
		return
	}
	b.WriteString("\n### Demo")
	if d.Duration > 0 {
		fmt.Fprintf(b, " · %.1f s", d.Duration)
	}
	b.WriteString("\n\n")
	if d.Why != "" {
		fmt.Fprintf(b, "**Unavailable** · %s\n\n", plainMD(d.Why))
	}
	for _, rel := range d.Images {
		if path := reportdir.DemoImage(r.folder, rel); path != "" {
			label := strings.TrimPrefix(rel, "demo/")
			*refs = append(*refs, reportRef{label: label, image: true, path: path, pos: offset + b.Len(), row: -1})
			fmt.Fprintf(b, "`%s`\n\n", inCode(label))
		}
	}
	if len(d.Chapters) == 0 {
		return
	}
	b.WriteString("**Chapters** · n/p select · ↵ play\n\n")
	for _, c := range d.Chapters {
		b.WriteString("- ")
		label := fmt.Sprintf("%05.2f s · %s", c.At, inCode(c.Title))
		*refs = append(*refs, reportRef{chapter: &c.At, label: label, pos: offset + b.Len(), row: -1})
		fmt.Fprintf(b, "`%s`\n", label)
	}
}

func graphicsMode(get func(string) string) string {
	switch strings.ToLower(get("TERM_PROGRAM")) {
	case "kitty", "ghostty", "wezterm":
		return "kitty"
	case "iterm.app", "iterm2":
		return "iterm"
	}
	term := get("TERM")
	switch {
	case get("KITTY_WINDOW_ID") != "" || get("WEZTERM_PANE") != "" || get("GHOSTTY_RESOURCES_DIR") != "" || strings.Contains(term, "kitty") || strings.Contains(term, "ghostty"):
		return "kitty"
	case get("ITERM_SESSION_ID") != "":
		return "iterm"
	case strings.Contains(term, "sixel") || strings.Contains(get("TERM_FEATURES"), "sixel"):
		return "sixel"
	}
	return ""
}

func passthrough() bool {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "tmux", "display-message", "-p", "#{version} #{allow-passthrough}").Output()
	return err == nil && supportsPassthrough(string(out))
}

func supportsPassthrough(info string) bool {
	fields := strings.Fields(info)
	var major, minor int
	if len(fields) != 2 {
		return false
	}
	_, err := fmt.Sscanf(fields[0], "%d.%d", &major, &minor)
	return err == nil && (major > 3 || major == 3 && minor >= 3) && (fields[1] == "on" || fields[1] == "all")
}

func demoPlayer(mode string, at, fps float64, has func(string) bool) []string {
	start := "--start=" + strconv.FormatFloat(at, 'f', -1, 64)
	if mode == "kitty" && has("mpv") {
		return []string{"mpv", "--vo=kitty", start}
	}
	if (mode == "iterm" || mode == "sixel") && (at == 0 || fps > 0) && has("timg") {
		flag := "-ps"
		if mode == "iterm" {
			flag = "-pi"
		}
		return []string{"timg", flag, "--frame-offset=" + strconv.FormatFloat(math.Round(at*fps), 'f', 0, 64)}
	}
	if has("mpv") {
		return []string{"mpv", start}
	}
	return nil
}

func (m *dashModel) playChapter(r *reportDoc, at float64) tea.Cmd {
	path := reportdir.DemoFile(r.folder, reportdir.Video)
	if path == "" {
		m.fail(fmt.Errorf("demo recording unavailable"))
		return nil
	}
	mode := graphicsMode(os.Getenv)
	note := ""
	if mode != "" && os.Getenv("TMUX") != "" && !passthrough() {
		mode = ""
		note = "External playback · terminal video needs tmux 3.3+ and allow-passthrough on"
	}
	var fps float64
	if r.manifest.Demo != nil {
		fps = r.manifest.Demo.FPS
	}
	argv := demoPlayer(mode, at, fps, func(name string) bool { _, err := exec.LookPath(name); return err == nil })
	if len(argv) == 0 {
		label := "demo (from start)"
		if note != "" {
			label += " · " + note
		}
		return m.openExternal(path, label)
	}
	cmd := exec.Command(argv[0], append(argv[1:], path)...)
	return tea.ExecProcess(cmd, func(err error) tea.Msg { return resultEvent{message: note, err: err} })
}
