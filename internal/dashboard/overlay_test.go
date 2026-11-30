// SPEC: _spec/internal/dashboard/dashboard-structure.puml
package dashboard

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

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

func TestTheFooterNamesThePaneTabReachesAndNoLongerOffersFAndG(t *testing.T) {
	m := sampleModel(140, 44, ui.GlyphsSafe)
	foot := ansi.Strip(m.footer(140))
	if !strings.HasPrefix(foot, "Ctrl+C quit   ⇥ file-tree   ") || strings.Contains(foot, "f files") || strings.Contains(foot, "g changes") {
		t.Errorf("on the tasks: %s", foot)
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	if foot = ansi.Strip(m.footer(140)); !strings.HasPrefix(foot, "Ctrl+C quit   ⇥ task dashboard   ") {
		t.Errorf("on the file tree: %s", foot)
	}
	if tree := ansi.Strip(strings.Join(m.renderFiles(60, 20), "\n")); !strings.Contains(tree, "f See files  g See changes") {
		t.Errorf("f and g live on the tree's header:\n%s", tree)
	}
	m.preview = true
	if foot = ansi.Strip(m.footer(140)); !strings.HasPrefix(foot, "Ctrl+C quit   ⇥ file   ") {
		t.Errorf("from the tree back to an open file: %s", foot)
	}
	a := sampleModel(140, 44, ui.GlyphsASCII)
	if foot = ansi.Strip(a.footer(140)); !strings.HasPrefix(foot, "Ctrl+C quit   Tab file-tree") {
		t.Errorf("the ASCII tier spells the key: %s", foot)
	}
	for _, card := range m.taskCard(m.selected, m.data.Tasks[m.selected], 60) {
		if strings.Contains(ansi.Strip(card), "f files") {
			t.Errorf("a card no longer offers f files: %q", ansi.Strip(card))
		}
	}
}
