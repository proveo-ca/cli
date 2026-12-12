// SPEC: _spec/internal/dashboard/review-reports.puml
package reportdir

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDemoGate(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	dir := folder(t, map[string]string{Video: "movie", "demo/chapters.json": `[{"at":3.2,"title":"Refresh"}]`, "demo/sheet.png": "sheet", "demo/pairs/a.before.jpg": "before", "demo/pairs/a.after.jpg": "after", "demo/pairs/a.diff.jpg": "diff"})
	d := Check(dir).Demo
	if d == nil || d.Why != "" || d.Duration != 0 || len(d.Chapters) != 1 || d.Chapters[0].At != 3.2 || strings.Join(d.Images, ",") != "demo/sheet.png,demo/pairs/a.before.jpg,demo/pairs/a.after.jpg,demo/pairs/a.diff.jpg" {
		t.Fatalf("%+v", d)
	}
	for _, data := range []string{"invalid", "[]", `[{"title":"no time"}]`, `[{"at":-1,"title":"negative"}]`, `[{"at":1,"title":" " }]`, strings.Repeat(" ", 65536) + "[]"} {
		if err := os.WriteFile(filepath.Join(dir, "demo/chapters.json"), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if d := Check(dir).Demo; d.Why == "" || len(d.Chapters) != 0 {
			t.Errorf("bad chapters accepted: %+v", d)
		}
	}
}

func TestDemoRejectsSymlinks(t *testing.T) {
	dir := folder(t, map[string]string{"demo/chapters.json": "[]"})
	if err := os.Symlink("chapters.json", filepath.Join(dir, Video)); err != nil {
		t.Skip(err)
	}
	if d := Check(dir).Demo; !strings.Contains(d.Why, Video) {
		t.Fatal(d)
	}
	if err := os.Symlink("..", filepath.Join(dir, "demo/pairs")); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{Video, "demo/pairs/thing.before.jpg", "../demo/sheet.png", "demo/../report.md"} {
		if DemoFile(dir, rel) != "" {
			t.Error(rel)
		}
	}
}
