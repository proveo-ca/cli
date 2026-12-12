// SPEC: _spec/internal/dashboard/review-reports.puml
package reportdir

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	Video        = "demo/demo.mp4"
	chaptersFile = "demo/chapters.json"
	sheetFile    = "demo/sheet.png"
	maxPairs     = 8
)

type Chapter struct {
	At    float64 `json:"at"`
	Title string  `json:"title"`
}

type Demo struct {
	Duration float64   `json:"duration,omitempty"`
	FPS      float64   `json:"fps,omitempty"`
	Chapters []Chapter `json:"chapters,omitempty"`
	Images   []string  `json:"images,omitempty"`
	Why      string    `json:"why,omitempty"`
}

var pairName = regexp.MustCompile(`^demo/pairs/([a-zA-Z0-9_-]{1,64})\.(before|after|diff)\.jpg$`)

func DemoFile(dir, rel string) string {
	if rel != Video && rel != chaptersFile && rel != sheetFile && !pairName.MatchString(rel) {
		return ""
	}
	path := filepath.Join(dir, rel)
	for p := filepath.Dir(path); p != filepath.Clean(dir); p = filepath.Dir(p) {
		if st, err := os.Lstat(p); err != nil || !st.IsDir() {
			return ""
		}
	}
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() == 0 {
		return ""
	}
	if rel == chaptersFile && st.Size() > 64<<10 || rel != Video && st.Size() > 16<<20 {
		return ""
	}
	return path
}

func DemoImage(dir, rel string) string {
	if rel != sheetFile && !pairName.MatchString(rel) {
		return ""
	}
	return DemoFile(dir, rel)
}

func checkDemo(dir string) *Demo {
	root := filepath.Join(dir, "demo")
	if st, err := os.Lstat(root); err != nil || !st.IsDir() {
		return nil
	}
	d := &Demo{}
	if DemoFile(dir, sheetFile) != "" {
		d.Images = append(d.Images, sheetFile)
	}
	pairs := filepath.Join(root, "pairs")
	if st, err := os.Lstat(pairs); err == nil && st.IsDir() {
		entries, _ := os.ReadDir(pairs)
		count := 0
		for _, e := range entries {
			if count == maxPairs {
				break
			}
			if !strings.HasSuffix(e.Name(), ".before.jpg") || DemoImage(dir, "demo/pairs/"+e.Name()) == "" {
				continue
			}
			count++
			base := "demo/pairs/" + strings.TrimSuffix(e.Name(), "before.jpg")
			for _, kind := range []string{"before", "after", "diff"} {
				rel := base + kind + ".jpg"
				if DemoFile(dir, rel) != "" {
					d.Images = append(d.Images, rel)
				}
			}
		}
	}
	video := DemoFile(dir, Video)
	if video == "" {
		d.Why = "Missing or invalid demo/demo.mp4"
		return d
	}
	d.Duration, d.FPS = probeVideo(video)
	data, err := os.ReadFile(DemoFile(dir, chaptersFile))
	var chapters []struct {
		At    *float64 `json:"at"`
		Title string   `json:"title"`
	}
	if err != nil || json.Unmarshal(data, &chapters) != nil || len(chapters) == 0 || len(chapters) > 128 {
		d.Why = "Expected 1–128 chapters in demo/chapters.json"
		return d
	}
	for i, c := range chapters {
		c.Title = strings.TrimSpace(c.Title)
		if c.At == nil || *c.At < 0 || (d.Duration > 0 && *c.At >= d.Duration) || c.Title == "" || len(c.Title) > 256 {
			d.Why = "Invalid timestamp or title at chapter " + strconv.Itoa(i+1)
			d.Chapters = nil
			break
		}
		d.Chapters = append(d.Chapters, Chapter{*c.At, c.Title})
	}
	return d
}

func probeVideo(path string) (float64, float64) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-protocol_whitelist", "file", "-f", "mov", "-select_streams", "v:0", "-show_entries", "format=duration:stream=avg_frame_rate", "-of", "default=nw=1", path).Output()
	if err != nil {
		return 0, 0
	}
	var duration, fps float64
	for line := range strings.Lines(string(out)) {
		key, val, _ := strings.Cut(strings.TrimSpace(line), "=")
		switch key {
		case "duration":
			if n, err := strconv.ParseFloat(val, 64); err == nil && n > 0 && !math.IsInf(n, 0) {
				duration = n
			}
		case "avg_frame_rate":
			a, b, _ := strings.Cut(val, "/")
			n, _ := strconv.Atoi(a)
			den, _ := strconv.Atoi(b)
			if n > 0 && den > 0 {
				fps = float64(n) / float64(den)
			}
		}
	}
	return duration, fps
}
