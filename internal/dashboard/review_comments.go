// SPEC: _spec/internal/dashboard/review-comments.puml
package dashboard

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/proveo-ca/proveo/internal/ui"
)

// notesIn maps each line of path that one of t's review comments covers to that comment's index.
func (m *dashModel) notesIn(t Task, path string) map[int]int {
	out := map[int]int{}
	tree := m.fileTree()
	for i, c := range m.commentsOf(t) {
		if c.path != path && tree.resolve(c.path) != path {
			continue
		}
		for l := c.line; l <= c.last(); l++ {
			if _, taken := out[l]; !taken {
				out[l] = i
			}
		}
	}
	return out
}

// noteCounts is how many of t's comments each file of the tree carries.
func (m *dashModel) noteCounts(t Task, tree *fileTree) map[string]int {
	out := map[string]int{}
	for _, c := range m.commentsOf(t) {
		if p := tree.resolve(c.path); p != "" {
			out[p]++
		}
	}
	return out
}

// underlined underlines a coloured line in the warn tone; the underline rides past each reset its colours carry.
func underlined(s string) string {
	on := ansi.Style{}.Underline(true).UnderlineColor(hexColor(ui.ColorWarn)).String()
	return on + strings.ReplaceAll(s, ansi.ResetStyle, ansi.ResetStyle+on) + ansi.Style{}.Underline(false).String()
}

// scrollTo brings line of the open file into view, a few rows down, in whichever mode it shows.
func (m *dashModel) scrollTo(line int) {
	d, mode := m.previewDoc, m.previewMode()
	row := line - 1
	switch mode {
	case previewUnified:
		row = rowOf(len(d.rows), func(i int) int { return d.rows[i].new }, line)
	case previewSplit:
		row = rowOf(len(d.pairs), func(i int) int { return d.pairs[i].right.new }, line)
	}
	m.previewScroll = max(0, row-3)
}

// rowOf is the first row whose new-side line is at or past line.
func rowOf(n int, lineAt func(int) int, line int) int {
	for i := range n {
		if l := lineAt(i); l >= line {
			return i
		}
	}
	return max(0, n-1)
}

// topLine is the new-side line at the top of the open file's view.
func (m *dashModel) topLine() int {
	d := m.previewDoc
	switch m.previewMode() {
	case previewUnified:
		for i := m.previewScroll; i < len(d.rows); i++ {
			if d.rows[i].new > 0 {
				return d.rows[i].new
			}
		}
	case previewSplit:
		for i := m.previewScroll; i < len(d.pairs); i++ {
			if d.pairs[i].right.new > 0 {
				return d.pairs[i].right.new
			}
		}
	}
	return m.previewScroll + 1
}

// openComment is t in a file: the review comment at or below the view's top, else the file's first, else the
// task's first; false when the task carries none.
func (m *dashModel) openComment() (tea.Cmd, bool) {
	comments := m.commentsOf(m.task())
	if len(comments) == 0 {
		m.say("No review comments on this task: no Inline comments in its report, no review threads on its PR")
		return nil, false
	}
	at, top := -1, m.topLine()
	for line, i := range m.previewDoc.notes {
		if c := comments[i]; line >= top && (at < 0 || c.line < comments[at].line || (c.line == comments[at].line && i < at)) {
			at = i
		}
	}
	if at < 0 {
		for _, i := range m.previewDoc.notes {
			if at < 0 || i < at {
				at = i
			}
		}
	}
	if at < 0 {
		at = 0
	}
	m.reviewOpen = true
	return m.showComment(at), true
}

// showComment selects comment i and brings it into view, opening its file when it lives in another.
func (m *dashModel) showComment(i int) tea.Cmd {
	comments := m.commentsOf(m.task())
	i = (i%len(comments) + len(comments)) % len(comments)
	m.reviewAt = i
	c := comments[i]
	tree := m.fileTree()
	path := tree.resolve(c.path)
	if path == "" {
		m.say(c.path + " is not among this task's files")
		return nil
	}
	if path == m.previewPath && m.previewDoc.path == path {
		m.scrollTo(c.line)
		return nil
	}
	tree.reveal(path)
	cmd := m.openFile()
	m.previewLine, m.previewLineFor = c.line, m.previewRequest
	return cmd
}

// commentKey is a key while a review comment shows: n p step through the task's comments, ↵ reads it in the
// report, t and Esc close it.
func (m *dashModel) commentKey(k string) (tea.Cmd, bool) {
	switch k {
	case "n", "]":
		return m.showComment(m.reviewAt + 1), true
	case "p", "[":
		return m.showComment(m.reviewAt - 1), true
	case "enter":
		t, comments := m.task(), m.commentsOf(m.task())
		if m.reviewAt >= len(comments) {
			return nil, true
		}
		if c := comments[m.reviewAt]; c.pos < 0 {
			return m.openExternal(c.url, "the comment on GitHub"), true
		}
		m.reportPos = comments[m.reviewAt].pos + 1
		m.reviewOpen = false
		m.openReport(t)
		return nil, true
	case "t", "esc":
		m.reviewOpen = false
		return nil, true
	}
	return nil, false
}

// severityStyle is a comment's tag in the tone of its weight.
func severityStyle(s string) func(...string) string {
	switch strings.ToUpper(s) {
	case "BLOCKER", "HIGH", "CRITICAL":
		return errorText.Render
	case "MEDIUM":
		return warnText.Render
	}
	return muted.Render
}

// commentCard is the open review comment as a card w cells wide: who wrote it and its state on the top edge, then
// tag, anchor and place in the list, its text, each reply, and the keys.
func (m *dashModel) commentCard(w int) []string {
	comments := m.commentsOf(m.task())
	if !m.reviewOpen || m.reviewAt >= len(comments) {
		return nil
	}
	c := comments[m.reviewAt]
	inner := max(10, w-4)
	place := ""
	if c.severity != "" {
		place = severityStyle(c.severity)("["+safeText(c.severity)+"]") + " "
	}
	place += muted.Render(safeText(c.anchor()) + fmt.Sprintf(" · %d of %d", m.reviewAt+1, len(comments)))
	lines := []string{ansi.Truncate(place, inner, "…")}
	for _, l := range strings.Split(ansi.Wordwrap(safeText(c.body), inner, ""), "\n") {
		lines = append(lines, inkText.Render(l))
	}
	for _, r := range c.replies {
		for i, l := range strings.Split(ansi.Wordwrap(safeText(r.author)+": "+safeText(r.body), inner-2, ""), "\n") {
			lead := "  "
			if i == 0 {
				lead = "↳ "
			}
			lines = append(lines, muted.Render(lead+l))
		}
	}
	if len(lines) > 12 {
		lines = append(lines[:11], muted.Render("…"))
	}
	open := hint("↵", "report")
	if c.pos < 0 {
		open = hint("↵", "on GitHub")
	}
	var state []string
	if c.outdated {
		state = append(state, m.stateChip("Outdated"))
	}
	if c.resolved {
		state = append(state, m.stateChip("Resolved"))
	}
	return m.commentFrame(m.chip(c.author), strings.Join(state, " "), lines, w, hint("n p", "next / previous")+"  "+open+"  "+hint("Esc", "close"))
}

// stateChip is Outdated or Resolved on the accent face, the palette's nearest to a pale yellow.
func (m *dashModel) stateChip(text string) string {
	if m.glyphs == ui.GlyphsASCII || m.glyphs == ui.GlyphsOff {
		return muted.Render("[" + text + "]")
	}
	return stateChipStyle.Render(" " + text + " ")
}

var stateChipStyle = lipgloss.NewStyle().Background(hexColor(ui.ColorWarn)).Foreground(dashBG)

// commentFrame is the brand card with chips on its top edge: the author on the left, the state on the right.
func (m *dashModel) commentFrame(left, right string, lines []string, w int, hints string) []string {
	out := m.frame(lines, w, hints, brand)
	tl, tr, hz := "╭", "╮", "─"
	if m.glyphs == ui.GlyphsASCII || m.glyphs == ui.GlyphsOff {
		tl, tr, hz = "+", "+", "-"
	}
	if ansi.StringWidth(left)+ansi.StringWidth(right)+6 > w {
		right = ""
	}
	left = ansi.Truncate(left, max(0, w-6-ansi.StringWidth(right)), "…")
	fill := max(0, w-4-ansi.StringWidth(left)-ansi.StringWidth(right))
	out[0] = brand.Render(tl+hz) + left + brand.Render(strings.Repeat(hz, fill)) + right + brand.Render(hz+tr)
	return out
}

// noteGlyph marks the gutter of a line a review comment covers, and a commented file in the tree.
func (m *dashModel) noteGlyph() string {
	if m.glyphs == ui.GlyphsASCII || m.glyphs == ui.GlyphsOff {
		return "*"
	}
	return "◆"
}

// pinReport puts the task's report above its files and counts each file's review comments, once per change.
func (m *dashModel) pinReport(t *fileTree) {
	task := m.task()
	key := task.ID + "\x00" + task.Report + "\x00" + strconv.Itoa(len(m.commentsOf(task))) + "\x00" + strconv.Itoa(len(t.src))
	if t.noteKey == key {
		return
	}
	t.noteKey, t.report, t.notes = key, nil, m.noteCounts(task, t)
	if task.Report != "" {
		t.report = &treeNode{name: "report.md", path: task.Report, report: true}
	}
}

// reportLine is the pinned report row: the mark, its name, and how many comments it anchors.
func (m *dashModel) reportLine(selected bool) string {
	lead := "  "
	if selected && m.focus == 1 {
		lead = brand.Render("› ")
	}
	name := inkText
	if selected {
		name = name.Bold(true)
	}
	line := lead + brand.Render(m.noteGlyph()) + " " + name.Render("report.md")
	switch n := len(m.task().Notes.comments); n {
	case 0:
		line += muted.Render("  the run's report")
	case 1:
		line += muted.Render("  1 comment")
	default:
		line += muted.Render("  " + strconv.Itoa(n) + " comments")
	}
	return line
}

// commentsOf is every review comment on t's lines, file by file and line by line: its agentic review's, named
// for the model and agent that wrote them, and the review threads of its PR on GitHub.
func (m *dashModel) commentsOf(t Task) []comment {
	agent := agentLabel(t.Agent)
	if r := t.Notes.reviewer; r != "" && agent != "" {
		agent = r + " on " + agent
	} else if r != "" {
		agent = r
	}
	var out []comment
	for _, c := range t.Notes.comments {
		c.author = firstNonEmpty(agent, "Agentic review")
		out = append(out, c)
	}
	out = append(out, m.metadata[metadataKey(t)].threads...)
	slices.SortStableFunc(out, func(a, b comment) int {
		if a.path != b.path {
			return strings.Compare(a.path, b.path)
		}
		return a.line - b.line
	})
	return out
}
