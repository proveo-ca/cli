// SPEC: _spec/internal/dashboard/review-reports.puml
package dashboard

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/proveo-ca/proveo/internal/reportdir"
)

func TestDemoPlayers(t *testing.T) {
	for _, tc := range []struct{ program, term, want string }{
		{"WezTerm", "", "mpv --vo=kitty --start=3.2"},
		{"ghostty", "", "mpv --vo=kitty --start=3.2"},
		{"", "xterm-kitty", "mpv --vo=kitty --start=3.2"},
		{"iTerm.app", "", "timg -pi --frame-offset=96"},
		{"", "xterm-sixel", "timg -ps --frame-offset=96"},
		{"", "alacritty", "mpv --start=3.2"},
	} {
		env := map[string]string{"TERM_PROGRAM": tc.program, "TERM": tc.term}
		mode := graphicsMode(func(k string) string { return env[k] })
		if got := strings.Join(demoPlayer(mode, 3.2, 30, func(string) bool { return true }), " "); got != tc.want {
			t.Errorf("%s: %s", tc.program, got)
		}
		if got := demoPlayer(mode, 3.2, 30, func(string) bool { return false }); got != nil {
			t.Errorf("missing players: %v", got)
		}
	}
}

func TestDemoChapterRefs(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "demo"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, reportdir.Video), []byte("movie"), 0600); err != nil {
		t.Fatal(err)
	}
	r := reportDoc{folder: dir, source: "# Demo review", manifest: reportdir.Manifest{Demo: &reportdir.Demo{Duration: 6, Chapters: []reportdir.Chapter{{At: 0, Title: "Start"}, {At: 3.2, Title: "Refresh"}}}}}
	r.render(50)
	if len(r.refs) != 2 || r.refs[0].row < 0 || r.refs[1].row <= r.refs[0].row || *r.refs[1].chapter != 3.2 {
		t.Fatalf("%+v", r.refs)
	}
	t.Setenv("PATH", t.TempDir())
	t.Setenv("TMUX", "")
	var got string
	m := dashModel{report: &r, reportAt: 1, opener: func(path string) error { got = path; return nil }}
	cmd, ok := m.reportKey("enter")
	if !ok || cmd == nil {
		t.Fatal("chapter did not open")
	}
	cmd()
	if got != filepath.Join(dir, reportdir.Video) {
		t.Fatal(got)
	}
}

func TestPlaybackRequiresTmuxPassthrough(t *testing.T) {
	for info, want := range map[string]bool{"3.2 on": false, "3.3a on": true, "3.7b off": false, "3.7b all": true, "": false} {
		if supportsPassthrough(info) != want {
			t.Errorf("tmux %q: want %v", info, want)
		}
	}
}
