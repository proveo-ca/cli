// SPEC: _spec/internal/dashboard/review-comments.puml
package dashboard

import (
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// reportRef is one place a report points at: a file range, or a local image.
type reportRef struct {
	label     string // as the report writes it: ci.yml:663:5, or the image's alt text
	path      string // the file as written, or the image's absolute path
	line, col int
	end       int // the last line of a range; 0 for one line
	image     bool
	diagram   bool // a report-folder diagram, opened from the host
	chapter   *float64
	pos       int // where it starts in the report's source
	row       int // the rendered row it sits on; -1 when the render split it
}

// comment is one review comment on lines of a file: an agentic review's, anchored in its report, or a GitHub
// review thread's, with its replies.
type comment struct {
	path               string // as the report or GitHub writes it
	line, col, end     int    // end is the last line it covers
	severity, body     string
	pos                int    // where its anchor starts in the report's source; -1 for a GitHub comment
	author             string // "Fable 5.2 on Claude Code", "Spencer Polk", "Copilot"
	url                string // a GitHub comment's page
	outdated, resolved bool
	replies            []reply
}

// reply is a later comment in a GitHub review thread.
type reply struct{ author, body string }

// annotations are a report's references and comments, parsed once from its Markdown.
type annotations struct {
	refs     []reportRef
	comments []comment
	reviewer string // the model the report says reviewed, from its "Reviewed by:" line
}

const anchorPattern = `([A-Za-z0-9_.@+/-]*[A-Za-z0-9_+-]):([0-9]+)(?::([0-9]+))?(?:-([0-9]+))?`

var (
	codeRef      = regexp.MustCompile("`" + anchorPattern + "[0-9,-]*`")
	imageRef     = regexp.MustCompile(`!\[([^\]]*)\]\(([^)\s]+)`)
	commentsHead = regexp.MustCompile(`(?im)^(#{1,6})\s*inline comments\s*$`)
	commentItem  = regexp.MustCompile("^\\s*[-*]\\s+`" + anchorPattern + "`\\s*(?:\\[([^\\]]+)\\])?\\s*(.*)$")
	headingLine  = regexp.MustCompile(`^(#{1,6})\s`)
	reviewedBy   = regexp.MustCompile(`(?im)^[\s>*_-]*reviewed by[*_]*:[*_]*\s*(.+?)[*_\s]*$`)
)

// parseAnnotations reads a report's source: its file references and images in order, and the comments
// under its "Inline comments" heading. dir is where the report lives, for its local images.
func parseAnnotations(source, dir string) annotations {
	var a annotations
	for _, m := range codeRef.FindAllStringSubmatchIndex(source, -1) {
		path := source[m[2]:m[3]]
		line := atoiAt(source, m, 2)
		if line > 0 && (strings.ContainsAny(path, "./") || isUpper(path)) {
			a.refs = append(a.refs, reportRef{label: strings.Trim(source[m[0]:m[1]], "`"), path: path, line: line,
				col: atoiAt(source, m, 3), end: atoiAt(source, m, 4), pos: m[2], row: -1})
		}
	}
	for _, m := range imageRef.FindAllStringSubmatchIndex(source, -1) {
		alt, ref := source[m[2]:m[3]], source[m[4]:m[5]]
		if p := localImage(dir, ref); p != "" {
			a.refs = append(a.refs, reportRef{label: firstNonEmpty(alt, filepath.Base(p)), path: p, image: true, pos: m[2], row: -1})
		}
	}
	slices.SortStableFunc(a.refs, func(x, y reportRef) int { return x.pos - y.pos })
	a.comments = parseComments(source)
	if m := reviewedBy.FindStringSubmatch(source); m != nil {
		a.reviewer = strings.TrimSpace(m[1])
	}
	return a
}

// atoiAt is submatch group g of m as a number; 0 when the group did not match.
func atoiAt(s string, m []int, g int) int {
	if m[2*g] < 0 {
		return 0
	}
	n, _ := strconv.Atoi(s[m[2*g]:m[2*g+1]])
	return n
}

// parseComments reads the list under "## Inline comments": each item a backticked path:line[:col][-end]
// anchor, an optional [SEVERITY], and the comment, which may run on over indented lines.
func parseComments(source string) []comment {
	head := commentsHead.FindStringSubmatchIndex(source)
	if head == nil {
		return nil
	}
	level := head[3] - head[2]
	var out []comment
	var open *comment
	at := head[1]
	for _, line := range strings.SplitAfter(source[head[1]:], "\n") {
		start := at
		at += len(line)
		line = strings.TrimRight(line, "\r\n")
		if h := headingLine.FindStringSubmatch(line); h != nil && len(h[1]) <= level {
			break
		}
		if m := commentItem.FindStringSubmatchIndex(line); m != nil && atoiAt(line, m, 2) > 0 {
			c := comment{path: line[m[2]:m[3]], line: atoiAt(line, m, 2), col: atoiAt(line, m, 3), end: atoiAt(line, m, 4),
				pos: start + m[2], body: strings.TrimSpace(line[m[12]:m[13]])}
			if m[10] >= 0 {
				c.severity = strings.TrimSpace(line[m[10]:m[11]])
			}
			out = append(out, c)
			open = &out[len(out)-1]
			continue
		}
		switch trimmed := strings.TrimSpace(line); {
		case trimmed == "" || open == nil:
			open = nil
		case strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t"):
			open.body = strings.TrimSpace(open.body + " " + trimmed)
		default:
			open = nil
		}
	}
	return out
}

// last is the comment's last line: its end, or its line.
func (c comment) last() int { return max(c.line, c.end) }

// anchor is the comment's place as the report wrote it: path:line[:col][-end].
func (c comment) anchor() string {
	s := c.path + ":" + strconv.Itoa(c.line)
	if c.col > 0 {
		s += ":" + strconv.Itoa(c.col)
	}
	if c.end > c.line {
		s += "-" + strconv.Itoa(c.end)
	}
	return s
}
