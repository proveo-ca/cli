// SPEC: _spec/internal/dashboard/dashboard-structure.puml
package dashboard

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/proveo-ca/proveo/internal/choiceui"
	"github.com/proveo-ca/proveo/internal/ui"
)

// confirmOf is the open yes/no card, or nil.
func confirmOf(m *dashModel) *confirmOverlay {
	o, _ := topOf[*confirmOverlay](m)
	return o
}

// showing says whether the top overlay is a T.
func showing[T overlay](m *dashModel) bool {
	_, ok := topOf[T](m)
	return ok
}

func TestTheTopOverlayTakesTheKeysAndAnAnswerCanOpenTheNext(t *testing.T) {
	m := sampleModel(120, 40, ui.GlyphsSafe)
	var second *confirmOverlay
	m.ask(choiceui.NewAttachConfirm("agent", "task", 120, 40), func() tea.Cmd {
		second = m.ask(choiceui.NewNotice("Second", nil, 120, 40), nil)
		return nil
	})
	m.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if len(m.overlays) != 1 || m.top() != second {
		t.Fatalf("the first card closes under the one its answer opened: %d open", len(m.overlays))
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.top() != nil {
		t.Error("the second card closes on its own answer")
	}
}

func TestCtrlCAsksOverAnyOpenCardAndItsAnswerQuits(t *testing.T) {
	m := sampleModel(120, 40, ui.GlyphsSafe)
	m.open(&helpOverlay{c: choiceui.NewHelp("Keys", helpSections(), 120, 40)})
	m.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	if o := confirmOf(m); o == nil || !o.exit || len(m.overlays) != 2 {
		t.Fatalf("ctrl+c stacks the exit confirm over the help: %d open", len(m.overlays))
	}
	m.Update(tea.KeyPressMsg{Code: 'e', Text: "e"})
	if _, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter}); cmd == nil || !m.exit {
		t.Error("accepting the exit confirm quits")
	}
}

// pressEnter sends ↵ the way the terminal does and returns what it starts.
func pressEnter(m *dashModel) tea.Cmd {
	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	return cmd
}
