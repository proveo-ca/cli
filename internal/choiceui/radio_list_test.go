// SPEC: _spec/internal/choiceui/wireframe.puml (MODEL ROW BEST-MODEL LIST)
package choiceui

import (
	"strings"
	"testing"
)

// bestModelRow is a model row whose API keys and plan cells each open a one-choice list.
func bestModelRow() *Form {
	list := func(cell int) *More {
		return &More{Cell: cell, Radio: true, Options: []string{"default", "claude-fable-5-2"}, On: []bool{true, false}}
	}
	return &Form{Title: "run claudecode — confirm or change this run", Rows: []Row{
		{Label: "model", Options: []string{"API keys", "plan", "Inkling", "Qwen 3.8"}, Cols: []int{0, 1, 2, 3},
			Lists: map[int]*More{0: list(0), 1: list(1)}},
	}}
}

func TestARadioListKeepsExactlyOneEntry(t *testing.T) {
	f := bestModelRow()
	cursor := 0
	for _, p := range []press{key(' '), named("down"), key(' '), key(' ')} {
		if out, done := f.key(&cursor, p, 120, 36); done {
			t.Fatalf("%q ended the form with %v", p.key+p.text, out)
		}
	}
	m := f.Rows[0].Lists[0]
	if m.On[0] || !m.On[1] {
		t.Errorf("ticks = %v; space picks the entry under the cursor, and again keeps it", m.On)
	}
	if got := f.ListChoice("model", 0); got != "claude-fable-5-2" {
		t.Errorf("ListChoice(model, 0) = %q", got)
	}
	if got := f.ListChoice("model", 1); got != "default" {
		t.Errorf("ListChoice(model, 1) = %q; the plan cell's list keeps its own answer", got)
	}
}

func TestARadioListDrawsRadioMarksUnderAnArrowedCell(t *testing.T) {
	f := opened(bestModelRow(), 0)
	frame := f.Render(120, 36)
	for _, want := range []string{"API keys ▾", "plan ▾", "(•) default", "( ) claude-fable-5-2", "space pick"} {
		if !strings.Contains(frame, want) {
			t.Errorf("frame lacks %q:\n%s", want, frame)
		}
	}
	if strings.Contains(frame, "[x]") || strings.Contains(frame, "[ ]") {
		t.Errorf("a radio list drew tick boxes:\n%s", frame)
	}
}

// Space on a radio cell with a list picks the cell and opens its list in one press.
func TestSpaceOnARadioCellWithAListPicksItAndOpensTheList(t *testing.T) {
	f := bestModelRow()
	cursor := 0
	for _, p := range []press{named("right"), key(' ')} {
		if out, done := f.key(&cursor, p, 120, 36); done {
			t.Fatalf("%q ended the form with %v", p.key+p.text, out)
		}
	}
	if got := f.Selection("model"); got != "plan" {
		t.Errorf("Selection(model) = %q, want plan", got)
	}
	if f.openList(cursor) != f.Rows[0].Lists[1] {
		t.Error("space on plan ▾ left its list closed")
	}
}
