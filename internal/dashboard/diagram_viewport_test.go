// SPEC: _spec/internal/dashboard/diagram-preview.puml
package dashboard

import (
	"bytes"
	"image/png"
	"os/exec"
	"testing"
)

func TestDiagramViewport(t *testing.T) {
	b := svgBox{100, 50, 32000, 16000}
	v := fitDiagram()
	visible := func() svgBox { return v.visible(b, 800, 400) }
	move := func(key string) { v.move(key, b, 800, 400) }
	if got := visible(); got != b {
		t.Fatalf("fit: %v", got)
	}
	move("+")
	if got := visible(); got != (svgBox{8100, 4050, 16000, 8000}) {
		t.Fatalf("center: %v", got)
	}
	for range 5 {
		move("right")
		move("down")
	}
	if got := visible(); got != (svgBox{16100, 8050, 16000, 8000}) {
		t.Fatalf("bottom right: %v", got)
	}
	for range 5 {
		move("h")
		move("k")
	}
	if got := visible(); got != (svgBox{100, 50, 16000, 8000}) {
		t.Fatalf("top left: %v", got)
	}
	move("-")
	if got := visible(); got != b {
		t.Fatalf("zoom out: %v", got)
	}
	for range 10 {
		move("+")
	}
	if v.zoom != 64 {
		t.Fatal(v)
	}
	move("0")
	if v != fitDiagram() {
		t.Fatal(v)
	}
	d := diagramModal{cols: 1024, rows: 1024}
	if w, h := d.dimensions(); w > 3200 || h > 2000 || w < 1 || h < 1 {
		t.Fatalf("bitmap %dx%d", w, h)
	}
}

func TestDiagramSVGRejectsInvalidBoundsAndExternalImages(t *testing.T) {
	for _, src := range []string{
		`<png/>`, `<svg/>`, `<svg viewBox="0 0 0 1"></svg>`, `<svg viewBox="0 0 NaN 10"></svg>`,
		`<svg viewBox="0 0 100 100"><image href="file:///tmp/secret"/></svg>`,
		`<svg viewBox="0 0 100 100"><use href="https://example.com/"/></svg>`,
		`<svg viewBox="0 0 10 10"><rect>`,
	} {
		if _, err := parseDiagramSVG([]byte(src)); err == nil {
			t.Errorf("accepted %q", src)
		}
	}
}

func TestDiagramRasterUsesOnlyVisibleSVGRegion(t *testing.T) {
	if _, err := exec.LookPath("resvg"); err != nil {
		t.Skip("resvg missing")
	}
	source := []byte(`<svg xmlns="http://www.w3.org/2000/svg" style="width:64000px;height:32000px" width="64000" height="32000" viewBox="0 0 64000 32000">
 <rect width="32000" height="32000" fill="red"/>
 <rect x="32000" width="32000" height="32000" fill="blue"/>
 <text x="63020" y="31800" font-family="sans-serif" font-size="160" fill="white">Label</text></svg>`)
	svg, err := parseDiagramSVG(source)
	if err != nil {
		t.Fatal(err)
	}
	v := fitDiagram()
	for range 6 {
		v.move("+", svg.bounds, 300, 150)
	}
	for range 200 {
		v.move("right", svg.bounds, 300, 150)
		v.move("down", svg.bounds, 300, 150)
	}
	for _, right := range []bool{true, false} {
		if !right {
			for range 200 {
				v.move("left", svg.bounds, 300, 150)
			}
		}
		data, err := svg.raster(v.visible(svg.bounds, 300, 150), 300, 150)
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		if img.Bounds().Dx() != 300 || img.Bounds().Dy() != 150 {
			t.Fatal(img.Bounds())
		}
		r, _, b, _ := img.At(1, 1).RGBA()
		if right && b <= r || !right && r <= b {
			t.Fatal("incorrect viewport colour")
		}
		white := 0
		for y := range 150 {
			for x := range 300 {
				_, g, _, _ := img.At(x, y).RGBA()
				if g > 32000 {
					white++
				}
			}
		}
		if right && white < 100 || !right && white > 0 {
			t.Fatalf("right=%t, label pixels=%d", right, white)
		}
	}
}
