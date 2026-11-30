// SPEC: _spec/internal/dashboard/dashboard-structure.puml
package dashboard

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/proveo-ca/proveo/internal/choiceui"
)

// overlay is a dialog over the whole dashboard: the top one takes every key until it is done.
type overlay interface {
	view() tea.View
	// key passes one key in; done takes the overlay off the stack, and cmd is what its answer starts.
	key(msg tea.KeyPressMsg) (done bool, cmd tea.Cmd)
	resize(w, h int)
}

func (m *dashModel) open(o overlay) { m.overlays = append(m.overlays, o) }

// top is the overlay that takes the keys; nil when none is open.
func (m *dashModel) top() overlay {
	if len(m.overlays) == 0 {
		return nil
	}
	return m.overlays[len(m.overlays)-1]
}

// topOf is the top overlay when it is a T.
func topOf[T overlay](m *dashModel) (T, bool) {
	t, ok := m.top().(T)
	return t, ok
}

// keyOverlay hands msg to the top overlay and takes it off the stack once it is done, under any card its answer opened.
func (m *dashModel) keyOverlay(msg tea.KeyPressMsg) tea.Cmd {
	o := m.top()
	done, cmd := o.key(msg)
	if done {
		m.overlays = slices.DeleteFunc(m.overlays, func(x overlay) bool { return x == o })
	}
	return cmd
}

// confirmOverlay is a yes/no card: yes runs on the accepting answer, no on any other.
type confirmOverlay struct {
	c      *choiceui.Confirmation
	yes    func() tea.Cmd
	no     func()
	attach string // the session an attach confirm hands the terminal to
	ports  string // the task a ports notice lists, refreshed when its probe answers
	exit   bool   // the exit confirm: it takes keys before Ctrl+C and Ctrl+G, and shows over the sbx tab
}

func (o *confirmOverlay) view() tea.View  { return o.c.View() }
func (o *confirmOverlay) resize(w, h int) { o.c.Update(tea.WindowSizeMsg{Width: w, Height: h}) }

func (o *confirmOverlay) key(msg tea.KeyPressMsg) (bool, tea.Cmd) {
	done, yes := o.c.Update(msg)
	switch {
	case !done:
		return false, nil
	case yes && o.yes != nil:
		return true, o.yes()
	case !yes && o.no != nil:
		o.no()
	}
	return true, nil
}

// ask opens a yes/no card; yes may be nil for a notice.
func (m *dashModel) ask(c *choiceui.Confirmation, yes func() tea.Cmd) *confirmOverlay {
	o := &confirmOverlay{c: c, yes: yes}
	m.open(o)
	return o
}

// helpOverlay is the keys card; ? closes it as well as its own answers.
type helpOverlay struct{ c *choiceui.Confirmation }

func (o *helpOverlay) view() tea.View { return o.c.View() }
func (o *helpOverlay) resize(w, h int) {
	o.c = choiceui.NewHelp("Keys", helpSections(), w, h)
}

func (o *helpOverlay) key(msg tea.KeyPressMsg) (bool, tea.Cmd) {
	done, _ := o.c.Update(msg)
	return done || msg.String() == "?", nil
}

// pickerOverlay is the new-instance card: a task, its prompt and branch start a queued run.
type pickerOverlay struct {
	p     *choiceui.TaskPicker
	start func(task, prompt, branch, ticket string) tea.Cmd
}

func (o *pickerOverlay) view() tea.View  { return o.p.View() }
func (o *pickerOverlay) resize(w, h int) { o.p.Update(tea.WindowSizeMsg{Width: w, Height: h}) }

func (o *pickerOverlay) key(msg tea.KeyPressMsg) (bool, tea.Cmd) {
	done, start := o.p.Update(msg)
	if !done || !start {
		return done, nil
	}
	task, prompt, branch := o.p.Result()
	return true, o.start(task, prompt, branch, o.p.Ticket())
}

// formOverlay is a review or verdict card: a choice and a body, sent on submit.
type formOverlay struct {
	r      *choiceui.ReviewStart
	submit func(choice int, body string) tea.Cmd
}

func (o *formOverlay) view() tea.View  { return o.r.View() }
func (o *formOverlay) resize(w, h int) { o.r.Update(tea.WindowSizeMsg{Width: w, Height: h}) }

func (o *formOverlay) key(msg tea.KeyPressMsg) (bool, tea.Cmd) {
	done, ok := o.r.Update(msg)
	if !done || !ok {
		return done, nil
	}
	return true, o.submit(o.r.Result())
}

// choiceOverlay is a card of several answers; answer gets the accepted one, 0 being Cancel.
type choiceOverlay struct {
	c      *choiceui.Choice
	answer func(int) tea.Cmd
}

func (o *choiceOverlay) view() tea.View  { return o.c.View() }
func (o *choiceOverlay) resize(w, h int) { o.c.Update(tea.WindowSizeMsg{Width: w, Height: h}) }

func (o *choiceOverlay) key(msg tea.KeyPressMsg) (bool, tea.Cmd) {
	if !o.c.Update(msg) {
		return false, nil
	}
	return true, o.answer(o.c.Answer())
}

// paster is an overlay with a text field that takes a paste.
type paster interface{ paste(tea.PasteMsg) }

func (o *pickerOverlay) paste(msg tea.PasteMsg) { o.p.Update(msg) }
func (o *formOverlay) paste(msg tea.PasteMsg)   { o.r.Update(msg) }
