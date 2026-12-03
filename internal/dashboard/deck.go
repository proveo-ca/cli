// SPEC: _spec/internal/dashboard/pr-stacks.puml
package dashboard

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/proveo-ca/proveo/internal/ui"
)

// stackFor is the stack of PRs task t's PR sits in, base first; nil when it stands alone.
func (m *dashModel) stackFor(t Task) []stackPR { return m.metadata[metadataKey(t)].stack }

// deckPick is the stacked PR selected in t's unfolded deck, as a task of its own.
func (m *dashModel) deckPick(t Task) (Task, bool) {
	stack := m.stackFor(t)
	if m.stackAt < 0 || m.stackAt >= len(stack) || !m.unfolded[t.ID] {
		return Task{}, false
	}
	return stackView(t, stack, m.stackAt), true
}

// seedStack gives each PR of a freshly read stack its own metadata: the PR and its review threads.
func (m *dashModel) seedStack(meta taskMetadata) {
	parent := -1
	for i, t := range m.data.Tasks {
		if t.ID == meta.id {
			parent = i
		}
	}
	if parent < 0 {
		return
	}
	for k, s := range meta.stack {
		c := stackView(m.data.Tasks[parent], meta.stack, k)
		key := metadataKey(c)
		pr := prOf(s.ReviewRequest)
		m.metadata[key] = taskMetadata{id: c.ID, key: key, pr: pr, prs: []prInfo{pr}, threads: s.threads, at: time.Now()}
	}
}

// prState is a stacked PR's state in one word, in its tone: what keeps it from merging, else ready or approved.
func prState(r ReviewRequest) (string, lipgloss.Style) {
	switch {
	case r.Draft:
		return "draft", muted
	case r.Mergeable == "CONFLICTING":
		return "conflicts", errorText
	case r.Checks.Failed > 0:
		return "CI failed", errorText
	case r.Checks.Pending > 0 || r.Mergeable == "UNKNOWN":
		return "checking", warnText
	case r.Decision == "APPROVED" || len(r.Reviews.Approved) > 0:
		return "approved", successText
	}
	return "ready", successText
}

// stackLine is the stacked card's line: the fold mark, a segment per PR in its state's tone, the count of each
// state, and the comments across the stack.
func (m *dashModel) stackLine(t Task, w int) string {
	stack := m.stackFor(t)
	open := m.unfolded[t.ID]
	fold := glyph(m.glyphs, markFoldClosed)
	ascii := m.glyphs == ui.GlyphsASCII || m.glyphs == ui.GlyphsOff
	if open {
		fold = glyph(m.glyphs, markFoldOpen)
	}
	line := muted.Render(fold) + " "
	var order []string
	counts := map[string]int{}
	comments := len(t.Notes.comments)
	for k, s := range stack {
		word, style := prState(s.ReviewRequest)
		seg := map[bool]string{false: "▮", true: "#"}[ascii]
		if word == "draft" {
			seg = map[bool]string{false: "▯", true: "-"}[ascii]
		}
		if open && k == m.stackAt && m.selected < len(m.data.Tasks) && m.data.Tasks[m.selected].ID == t.ID {
			style = brand.Bold(true)
		}
		line += style.Render(seg)
		if counts[word] == 0 {
			order = append(order, word)
		}
		counts[word]++
		comments += len(s.threads)
	}
	if comments > 0 {
		line += " " + warnText.Render(m.noteGlyph()+strconv.Itoa(comments))
	}
	slices.SortStableFunc(order, func(a, b string) int { return slices.Index(stateOrder, a) - slices.Index(stateOrder, b) })
	parts := make([]string, 0, len(order))
	for _, word := range order {
		parts = append(parts, fmt.Sprintf("%d %s", counts[word], word))
	}
	line += "  " + muted.Render(strings.Join(parts, " · "))
	return ansi.Truncate(line, w, "…")
}

// unfoldedStack says whether t shows its stack as a deck under its card.
func (m *dashModel) unfoldedStack(t Task) bool {
	return m.view == 0 && m.unfolded[t.ID] && len(m.stackFor(t)) > 1
}

// deckRows are an unfolded stack's PRs as full cards in the queue's grid under its card, base first.
func (m *dashModel) deckRows(i int, t Task, w int) []string {
	stack := m.stackFor(t)
	const indent = 3
	room := max(cardMinWidth, w-indent)
	cols, width := cardGrid(room)
	m.deckCols = cols
	cards := make([][]string, 0, len(stack))
	for k := range stack {
		cards = append(cards, m.deckCard(t, stack, k, i == m.selected && k == m.stackAt, width))
	}
	var out []string
	for _, line := range placeCards(cards, cols, width, cardGap, room) {
		out = append(out, ruleText.Render(" "+glyph(m.glyphs, markGuide)+" ")+line)
	}
	return out
}

// deckCard is one stacked PR as a full card: state mark, title and number; author and age; head onto the PR below;
// size and comments; what blocks the merge; its keys. A k/n chip rides the top edge.
func (m *dashModel) deckCard(parent Task, stack []stackPR, k int, selected bool, w int) []string {
	inner := max(1, w-4)
	r := stack[k].ReviewRequest
	word, style := prState(r)
	mark := glyph(m.glyphs, markQueued)
	switch word {
	case "conflicts", "CI failed":
		mark = glyph(m.glyphs, markFailed)
	case "approved", "ready":
		mark = glyph(m.glyphs, markDone)
	}
	if mark != "" {
		mark = style.Render(mark) + " "
	}
	num := "#" + strconv.Itoa(r.Number)
	title := inkText
	if selected {
		title = title.Bold(true)
	}
	room := inner - ansi.StringWidth(num) - 2 - ansi.StringWidth(ansi.Strip(mark))
	first := pad(mark+title.Render(ansi.Truncate(safeText(r.Title), max(1, room), "…")), inner-ansi.StringWidth(num)) + linked(r.URL, num)
	var by []string
	if r.Author != "" {
		by = append(by, "@"+safeText(r.Author))
	}
	if !r.Created.IsZero() {
		by = append(by, ago(r.Created, m.now()))
	}
	if r.Draft {
		by = append(by, "draft")
	}
	who := strings.Join(by, " · ")
	onto := safeText(r.Base)
	if k > 0 {
		onto = "#" + strconv.Itoa(stack[k-1].Number) + " " + onto
	}
	branch := keepTail(safeText(r.Head), max(4, inner-ansi.StringWidth(onto)-3)) + " → " + onto
	size := muted.Render(fmt.Sprintf("%d %s · +%d -%d", len(r.Files), plural(len(r.Files), "file", "files"), r.Additions, r.Deletions))
	if n := len(stack[k].threads) + len(stackView(parent, stack, k).Notes.comments); n > 0 {
		size += "  " + warnText.Render(m.noteGlyph()+strconv.Itoa(n))
	}
	state := r.statusLine()
	actions := ruleText.Render("↵ agentic review   o on GitHub   t details")
	if selected {
		actions = hint("↵", "agentic review") + "   " + hint("o", "on GitHub") + "   " + hint("t", "details")
	}
	body := []string{first, cardDivider, muted.Render(ansi.Truncate(who, inner, "…")), muted.Render(ansi.Truncate(branch, inner, "…")),
		ansi.Truncate(size, inner, "…"), ansi.Truncate(state, inner, "…"), cardDivider, ansi.Truncate(actions, inner, "…")}
	if m.lay.short {
		body = []string{first, ansi.Truncate(state, inner, "…"), ansi.Truncate(actions, inner, "…")}
	}
	return m.cardFrame(body, w, m.chip(fmt.Sprintf("%d/%d", k+1, len(stack))), selected, m.verdictChip(prVerdict{r.Decision, r.Reviews}))
}

// deckKey is a key on a stacked card: space folds the deck, ← → walk it, o opens the selected PR on GitHub.
func (m *dashModel) deckKey(k string) (tea.Cmd, bool) {
	if m.view != 0 || m.selected >= len(m.data.Tasks) {
		return nil, false
	}
	parent := m.data.Tasks[m.selected]
	stack := m.stackFor(parent)
	if len(stack) < 2 {
		return nil, false
	}
	switch k {
	case " ", "space":
		if m.unfolded == nil {
			m.unfolded = map[string]bool{}
		}
		m.unfolded[parent.ID] = !m.unfolded[parent.ID]
		if !m.unfolded[parent.ID] {
			m.stackAt = -1
		}
		return m.rescope(), true
	case "left", "right":
		if !m.unfolded[parent.ID] {
			return nil, false
		}
		step := 1
		if k == "left" {
			step = -1
		}
		m.stackAt = min(max(-1, m.stackAt+step), len(stack)-1)
		return m.rescope(), true
	case "o":
		if t := m.task(); t.stackParent != "" {
			return m.openExternal(t.Ticket, "#"+strconv.Itoa(t.Review.Number)+" on GitHub"), true
		}
	}
	return nil, false
}

// rescope reads the newly selected task or PR: its changes, files, sandbox and metadata.
func (m *dashModel) rescope() tea.Cmd {
	m.preview, m.reviewOpen = false, false
	m.changes, m.taskFiles, m.filesSource = nil, nil, ""
	m.changesLoad.err, m.filesLoad.err = "", ""
	t := m.task()
	return tea.Batch(m.readChanges(t), m.readFiles(t), m.readGuest(t), m.readMetadata(t))
}

// deckHints name the deck's keys on a stacked card.
func (m *dashModel) deckHints(add func(k, action string)) {
	if m.view != 0 || m.selected >= len(m.data.Tasks) {
		return
	}
	parent := m.data.Tasks[m.selected]
	n := len(m.stackFor(parent))
	if n < 2 {
		return
	}
	if !m.unfolded[parent.ID] {
		add(m.keyCap("space"), "unfold "+strconv.Itoa(n)+" PRs")
		return
	}
	add("← →", "PR")
	add(m.keyCap("space"), "fold")
	if m.stackAt >= 0 {
		add("o", "on GitHub")
	}
}

// stateOrder lists a stack's PR states most blocking first, so a narrow card keeps what stops the merge.
var stateOrder = []string{"conflicts", "CI failed", "checking", "draft", "ready", "approved"}
