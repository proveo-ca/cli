// SPEC: _spec/internal/dashboard/review-reports.puml
package dashboard

import (
	"regexp"
	"strings"

	"github.com/proveo-ca/proveo/internal/ui"
)

// wbsNode is one @startwbs line: its depth, label, and the git status its review-map colour stands for.
type wbsNode struct {
	depth  int
	label  string
	status byte
}

var (
	wbsLine   = regexp.MustCompile(`^\s*(\*+|\++|-+)(_)?(?:\[(#?[A-Za-z0-9]+)\])?\s*(.*)$`)
	wbsStereo = regexp.MustCompile(`\s*<<[^>]+>>\s*$`)
	creole    = strings.NewReplacer("~_", "_", "~*", "*", "~/", "/", `""`, "", "**", "", "//", "", "__", "")
)

// wbsStatus maps the review-map leaf colours, read as lowercase hex without "#", to the status letters the tree prints.
var wbsStatus = map[string]byte{"d9f2e4": 'A', "fcefd4": 'M', "f7dcdc": 'D', "dfe6f7": 'R'}

// parseWBS reads a @startwbs source's nodes in order; styles, comments and directives are skipped.
func parseWBS(src string) []wbsNode {
	var out []wbsNode
	in, style, legend, multi := false, false, false, -1
	for raw := range strings.SplitSeq(src, "\n") {
		line := strings.TrimSpace(raw)
		lower := strings.ToLower(line)
		switch {
		case strings.HasPrefix(lower, "@startwbs"):
			in = true
			continue
		case strings.HasPrefix(lower, "@endwbs") || !in:
			in = in && !strings.HasPrefix(lower, "@endwbs")
			continue
		case multi >= 0:
			if strings.HasSuffix(line, ";") {
				multi = -1
			}
			continue
		case lower == "<style>" || strings.HasPrefix(lower, "<style"):
			style = true
			continue
		case lower == "</style>":
			style = false
			continue
		case strings.HasPrefix(lower, "legend"):
			legend = true
			continue
		case strings.HasPrefix(lower, "endlegend"):
			legend = false
			continue
		case style || legend || line == "" || strings.HasPrefix(line, "'") || strings.HasPrefix(line, "!"):
			continue
		}
		m := wbsLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		label := strings.TrimSpace(wbsStereo.ReplaceAllString(m[4], ""))
		if rest, ok := strings.CutPrefix(label, ":"); ok {
			label = rest
			if !strings.HasSuffix(label, ";") {
				multi = len(out)
			}
			label = strings.TrimSuffix(label, ";")
		}
		out = append(out, wbsNode{depth: len(m[1]), label: creole.Replace(strings.TrimSpace(label)), status: wbsStatus[strings.TrimPrefix(strings.ToLower(m[3]), "#")]})
	}
	return out
}

// drawWBS lays the nodes out as a tree: edges between siblings, a coloured status letter on each changed leaf.
func drawWBS(nodes []wbsNode, glyphs ui.GlyphTier) []string {
	tee, last, bar := "├─ ", "└─ ", "│  "
	if glyphs == ui.GlyphsASCII || glyphs == ui.GlyphsOff {
		tee, last, bar = "|- ", "`- ", "|  "
	}
	rows := make([]string, 0, len(nodes))
	open := map[int]bool{}
	for i, n := range nodes {
		more := false
		for _, next := range nodes[i+1:] {
			if next.depth < n.depth {
				break
			}
			if next.depth == n.depth {
				more = true
				break
			}
		}
		var b strings.Builder
		for d := 2; d < n.depth; d++ {
			if open[d] {
				b.WriteString(bar)
			} else {
				b.WriteString("   ")
			}
		}
		if n.depth > 1 {
			if more {
				b.WriteString(tee)
			} else {
				b.WriteString(last)
			}
		}
		open[n.depth] = more
		line := muted.Render(b.String())
		if n.status != 0 {
			line += statusStyle(n.status).Bold(true).Render(string(n.status)) + " " + statusStyle(n.status).Render(n.label)
		} else {
			line += inkText.Render(n.label)
		}
		rows = append(rows, line)
	}
	return rows
}
