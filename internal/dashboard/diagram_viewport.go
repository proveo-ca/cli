// SPEC: _spec/internal/dashboard/diagram-preview.puml
package dashboard

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

type svgBox struct{ x, y, w, h float64 }

type diagramSVG struct {
	bounds svgBox
	body   []byte
}

func readViewBox(root xml.StartElement) (svgBox, error) {
	invalid := errors.New("invalid PlantUML SVG viewBox")
	if root.Name.Local != "svg" {
		return svgBox{}, invalid
	}
	for _, attr := range root.Attr {
		if attr.Name.Local != "viewBox" {
			continue
		}
		values := strings.Fields(strings.ReplaceAll(attr.Value, ",", " "))
		if len(values) != 4 {
			return svgBox{}, invalid
		}
		var b svgBox
		for i, dst := range []*float64{&b.x, &b.y, &b.w, &b.h} {
			n, err := strconv.ParseFloat(values[i], 64)
			if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
				return svgBox{}, invalid
			}
			*dst = n
		}
		if b.w <= 0 || b.h <= 0 {
			return svgBox{}, invalid
		}
		return b, nil
	}
	return svgBox{}, invalid
}

// parseDiagramSVG keeps the drawing after the root opening tag.
func parseDiagramSVG(data []byte) (diagramSVG, error) {
	var svg diagramSVG
	dec := xml.NewDecoder(bytes.NewReader(data))
	for {
		tok, err := dec.Token()
		if err == io.EOF && svg.body != nil {
			return svg, nil
		}
		if err != nil {
			return diagramSVG{}, errors.New("invalid PlantUML SVG")
		}
		switch el := tok.(type) {
		case xml.Directive:
			return diagramSVG{}, errors.New("unexpected directive in PlantUML SVG")
		case xml.StartElement:
			if svg.body == nil {
				svg.bounds, err = readViewBox(el)
				if err != nil {
					return diagramSVG{}, err
				}
				svg.body = data[dec.InputOffset():]
			}
			switch el.Name.Local {
			case "image", "feImage", "use":
				for _, attr := range el.Attr {
					if attr.Name.Local == "href" && !strings.HasPrefix(attr.Value, "#") && !strings.HasPrefix(attr.Value, "data:image/png;base64,") {
						return diagramSVG{}, errors.New("diagram contains an external image or reference")
					}
				}
			}
		}
	}
}

type diagramViewport struct {
	zoom   int
	cx, cy float64
}

func fitDiagram() diagramViewport { return diagramViewport{1, .5, .5} }

func (v diagramViewport) visible(b svgBox, w, h int) svgBox {
	scale := min(float64(w)/b.w, float64(h)/b.h) * float64(v.zoom)
	width, height := min(b.w, float64(w)/scale), min(b.h, float64(h)/scale)
	return svgBox{b.x + v.cx*b.w - width/2, b.y + v.cy*b.h - height/2, width, height}
}

func (v *diagramViewport) move(key string, b svgBox, w, h int) {
	box := v.visible(b, w, h)
	switch key {
	case "+", "=":
		v.zoom = min(v.zoom*2, 64)
	case "-", "_":
		v.zoom = max(v.zoom/2, 1)
	case "0":
		*v = fitDiagram()
	case "left", "h":
		v.cx -= box.w / b.w / 3
	case "right", "l":
		v.cx += box.w / b.w / 3
	case "up", "k":
		v.cy -= box.h / b.h / 3
	case "down", "j":
		v.cy += box.h / b.h / 3
	}
	box = v.visible(b, w, h)
	dx, dy := box.w/b.w/2, box.h/b.h/2
	v.cx = min(1-dx, max(dx, v.cx))
	v.cy = min(1-dy, max(dy, v.cy))
}

// raster reads only the selected viewBox into a pane-sized bitmap.
func (s diagramSVG) raster(box svgBox, w, h int) ([]byte, error) {
	scale := min(float64(w)/box.w, float64(h)/box.h)
	width, height := max(1, int(math.Round(box.w*scale))), max(1, int(math.Round(box.h*scale)))
	start := fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" width="%d" height="%d" viewBox="%g %g %g %g">`, width, height, box.x, box.y, box.w, box.h)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "resvg", diagramRasterArgs()...)
	cmd.Stdin = io.MultiReader(strings.NewReader(start), bytes.NewReader(s.body))
	data, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("rasterize diagram with resvg: %w", err)
	}
	return data, nil
}

var diagramRasterArgs = sync.OnceValue(func() []string {
	args := []string{"--quiet"}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	for _, family := range []string{"sans-serif", "monospace", "serif"} {
		name, err := exec.CommandContext(ctx, "fc-match", "-f", "%{family[0]}", family).Output()
		font := strings.TrimSpace(string(name))
		if err != nil || font == "" {
			if runtime.GOOS != "linux" {
				continue
			}
			font = map[string]string{"sans-serif": "DejaVu Sans", "monospace": "DejaVu Sans Mono", "serif": "DejaVu Serif"}[family]
		}
		args = append(args, "--"+family+"-family", font)
		if family == "sans-serif" {
			args = append(args, "--font-family", font)
		}
	}
	return append(args, "-", "-c")
})
