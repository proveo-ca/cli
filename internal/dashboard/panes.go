// SPEC: _spec/internal/dashboard/dashboard-structure.puml
package dashboard

import (
	tea "charm.land/bubbletea/v2"

	"github.com/proveo-ca/proveo/internal/ui"
)

// pane is one mode of a dashboard pane: it draws itself, takes the keys it owns, and names them in the footer.
type pane interface {
	render(w, h int) []string
	key(k string) (tea.Cmd, bool)
	hints(add func(k, action string))
}

// right is the right pane's mode: an open file over a report over the view's own list.
func (m *dashModel) right() pane {
	switch {
	case m.preview:
		return previewPane{m}
	case m.report != nil:
		return reportPane{m}
	case m.view == scheduleView:
		return schedulePane{m}
	}
	return tasksPane{m}
}

// left is the left pane's mode: the selected job in the schedule, the task's files everywhere else.
func (m *dashModel) left() pane {
	if m.view == scheduleView {
		return jobPane{m}
	}
	return treePane{m}
}

// focused is the pane the keys go to before the dashboard's own.
func (m *dashModel) focused() pane {
	if m.focus == 1 {
		return m.left()
	}
	return m.right()
}

// tasksPane is views 1 and 2: the task cards, or the task graph.
type tasksPane struct{ m *dashModel }

func (p tasksPane) render(w, h int) []string { return p.m.renderTasks(w, h) }

func (p tasksPane) key(k string) (tea.Cmd, bool) {
	if cmd, ok := p.m.deckKey(k); ok {
		return cmd, true
	}
	m, t := p.m, p.m.task()
	switch k {
	case "enter":
		return m.taskEnter(), true
	case "p":
		return m.openPorts(t), true
	case "s":
		if m.endedRun(t) && m.canFollowUp(t) {
			m.openFollowUp(t)
		}
	case "r":
		return m.retry(t), true
	case "x":
		m.openCleanUp(t)
	default:
		return nil, false
	}
	return nil, true
}

func (p tasksPane) hints(add func(k, action string)) {
	m, t := p.m, p.m.task()
	add("↑↓", "move")
	switch {
	case t.Review != nil:
		add("↵", "Agentic review")
	case m.endedRun(t):
		switch {
		case t.Report != "":
			add("↵", "Report")
			if m.canFollowUp(t) {
				add("s", "follow up")
			}
		case m.canFollowUp(t):
			add("↵", "Follow up")
		}
		if canRetry(t) {
			add("r", "retry")
		}
		if canCleanUp(t) {
			add("x", "clean up")
		}
	case t.ID != "" && m.groupOf(t) == 1:
		add("↵", "Follow up")
	case t.Live:
		add("↵", "Attach")
		if m.liveCleanUp(t) {
			add("x", "clean up")
		}
	}
	if t.ID != "" {
		action := "See details"
		if m.details {
			action = "close details"
		}
		add("t", action)
	}
	if t.Guest && t.Sandbox != "" {
		add("p", "ports")
	}
	if _, ok := m.verdictFor(t); ok {
		add("v", "verdict")
	}
	m.deckHints(add)
}

// schedulePane is view 3: schedule.yml as a week grid and its jobs.
type schedulePane struct{ m *dashModel }

func (p schedulePane) render(w, h int) []string         { return p.m.renderSchedule(w, h) }
func (p schedulePane) key(k string) (tea.Cmd, bool)     { return p.m.scheduleKey(k) }
func (p schedulePane) hints(add func(k, action string)) { p.m.scheduleHints(add) }

// jobPane is the schedule's left pane: the selected job.
type jobPane struct{ m *dashModel }

func (p jobPane) render(w, h int) []string     { return p.m.renderJob(w, h) }
func (p jobPane) key(string) (tea.Cmd, bool)   { return nil, false }
func (p jobPane) hints(func(k, action string)) {}

// reportPane is an ended run's report, its references and its selection.
type reportPane struct{ m *dashModel }

func (p reportPane) render(w, h int) []string { return p.m.renderReport(w, h) }

func (p reportPane) key(k string) (tea.Cmd, bool) {
	if p.m.focus != 2 {
		return nil, false
	}
	return p.m.reportKey(k)
}

func (p reportPane) hints(add func(k, action string)) {
	m := p.m
	if m.sel.on {
		add("y", "copy")
		add("↑↓", "extend")
		add("Esc", "clear")
		add("Y", "copy all")
		return
	}
	add("Esc", "back to tasks")
	add("↑↓", "scroll")
	add("n p", "next / previous reference")
	if r := m.report; m.reportAt >= 0 && m.reportAt < len(r.refs) {
		add("↵", "open "+safeText(r.refs[m.reportAt].label))
	}
	add("v", "select")
	add("Y", "copy all")
	add("o", "open in the system viewer")
	if t := m.task(); t.ID == m.report.task && m.endedRun(t) && m.canFollowUp(t) {
		add("s", "follow up")
	}
}

// previewPane is one open file: its text, its diff, or a diagram's sketch.
type previewPane struct{ m *dashModel }

func (p previewPane) render(w, h int) []string {
	rows := p.m.renderPreview(w, h)
	if card := p.m.commentCard(w); len(card) > 0 && len(card) < len(rows) {
		copy(rows[len(rows)-len(card):], card)
	}
	return rows
}

func (p previewPane) key(k string) (tea.Cmd, bool) {
	m := p.m
	if m.focus != 2 {
		return nil, false
	}
	if m.reviewOpen {
		if cmd, ok := m.commentKey(k); ok {
			return cmd, true
		}
	}
	if k == "t" {
		return m.openComment()
	}
	return m.readingKey(k)
}

func (p previewPane) hints(add func(k, action string)) {
	m := p.m
	if m.reviewOpen {
		add("n p", "next / previous comment")
		add("↵", "read it in the report")
		add("Esc", "close")
		return
	}
	if len(m.commentsOf(m.task())) > 0 {
		label := "review comments"
		if len(m.task().Notes.comments) > 0 {
			label = "agentic review"
		}
		add("t", label)
	}
	add("Esc", "back to files")
	add("↑↓", "scroll")
	add("n p", "next / previous file")
	if isDiagram(m.previewPath) {
		if m.diagramSource {
			add("s", "sketch")
		} else {
			add("s", "source")
		}
		add("z", "zoom")
		add("o", "open SVG")
	}
	if m.patch {
		add("d", "file")
		if m.split {
			add("u", "unified")
		} else {
			add("i", "side by side")
		}
	} else {
		add("d", "diff")
	}
	if _, ok := m.runningReview(); ok {
		add("a", "attach review")
	}
}

// treePane is the task's files or changes, as a tree or a flat list, with its filter.
type treePane struct{ m *dashModel }

func (p treePane) render(w, h int) []string { return p.m.renderFiles(w, h) }

func (p treePane) key(k string) (tea.Cmd, bool) {
	switch k {
	case "n", "p":
		return p.m.treeOpen(k), true
	case "enter":
		return p.m.treeEnter(), true
	}
	return nil, false
}

func (p treePane) hints(add func(k, action string)) {
	m := p.m
	if t := m.tree; t != nil && t.editing {
		add("↵", "keep filter")
		add("Esc", "clear")
		add("↑↓", "move")
		return
	}
	add("Esc", "back to tasks")
	add("↑↓", "move")
	if n := m.fileTree().selected(); n != nil && n.dir {
		add("↵", "Fold")
	} else if n != nil {
		add("↵", "Open file")
	}
	add("/", "filter")
	add("←→", "fold")
	add("`", "tree/flat")
	add("n p", "open next / previous")
}

// keyCap is a key's cap in the footer: ⇥ for tab and ␣ for space, spelled out at the ASCII tier.
func (m *dashModel) keyCap(k string) string {
	ascii := m.glyphs == ui.GlyphsASCII || m.glyphs == ui.GlyphsOff
	switch k {
	case "tab":
		if ascii {
			return "Tab"
		}
		return "⇥"
	case "space":
		if ascii {
			return "space"
		}
		return "␣"
	}
	return k
}

// tabHint names the pane tab moves the keys to: the file tree from the right, the right pane's own name from the tree.
func (m *dashModel) tabHint() string {
	if m.view == scheduleView || (m.tree != nil && m.tree.editing && m.focus == 1) {
		return ""
	}
	to := "file-tree"
	if m.focus == 1 {
		switch {
		case m.preview:
			to = "file"
		case m.report != nil:
			to = "report"
		case m.view == 1:
			to = "task graph"
		default:
			to = "task dashboard"
		}
	}
	return hint(m.keyCap("tab"), to)
}
