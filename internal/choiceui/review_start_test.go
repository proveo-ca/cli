// SPEC: _spec/internal/dashboard/review-requests.puml
package choiceui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

var (
	reviewSpace = tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	reviewTab   = tea.KeyPressMsg{Code: tea.KeyTab}
)

func TestTheReviewStartCardPicksATemplateAndTakesNotes(t *testing.T) {
	r := NewReviewStart("#3975 Move cloud accounts · @dana", "Claude Code · headless", []ReviewTemplate{
		{"Adversarial review", "map first, adversarial findings"}, {"Concern-led review", "driven by my concerns"}, {"Map + demo", "reviewer aids"},
	}, 120, 40)
	out := plain(r.View().Content)
	for _, want := range []string{"Start a review", "#3975 Move cloud accounts", "Claude Code · headless", "Prompt", "› ● Adversarial review",
		"○ Concern-led review", "Notes", "optional: concerns", "Start", "Cancel", "↑↓ move · space pick · tab notes", "esc cancel", "╭", "╰"} {
		if !strings.Contains(out, want) {
			t.Errorf("the card lacks %q:\n%s", want, out)
		}
	}
	key := func(k tea.KeyPressMsg) (bool, bool) { return r.Update(k) }
	key(tea.KeyPressMsg{Code: tea.KeyUp})
	if sel, _ := r.Result(); sel != 0 || r.at != 2 {
		t.Errorf("up from the first: picked %d, cursor %d; want 0 kept, the cursor wrapped to 2", sel, r.at)
	}
	key(reviewSpace)
	if sel, _ := r.Result(); sel != 2 {
		t.Errorf("space picked %d, want 2", sel)
	}
	key(tea.KeyPressMsg{Code: tea.KeyDown})
	key(tea.KeyPressMsg{Code: tea.KeyDown})
	key(reviewSpace)
	for _, c := range "auth flow" {
		key(tea.KeyPressMsg{Code: c, Text: string(c)})
	}
	key(tea.KeyPressMsg{Code: tea.KeyBackspace})
	key(tea.KeyPressMsg{Code: tea.KeyLeft})
	key(tea.KeyPressMsg{Code: 'X', Text: "X"})
	r.Update(tea.PasteMsg{Content: "  and\nlogs "})
	if sel, notes := r.Result(); sel != 1 || notes != "auth flXand logso" {
		t.Errorf("template %d, notes %q; a typed letter moves into the notes, and space types there", sel, notes)
	}
	out = plain(r.View().Content)
	if !strings.Contains(out, "● Concern-led review") || !strings.Contains(out, "type notes · tab prompt") || strings.Contains(out, "› ● Concern-led") {
		t.Errorf("in the notes the chosen template stays marked, the cursor leaves the choices, and the key line says how back:\n%s", out)
	}
	if done, start := key(tea.KeyPressMsg{Code: 's', Text: "s"}); done || start {
		t.Error("a typed letter is a note, not a button")
	}
	key(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	key(tea.KeyPressMsg{Code: tea.KeyDown})
	if done, start := key(tea.KeyPressMsg{Code: tea.KeyEnter}); !done || !start {
		t.Error("enter should start")
	}
	if sel, _ := r.Result(); sel != 1 {
		t.Errorf("enter started template %d, want the picked 1 and never the hovered one", sel)
	}
	c := NewReviewStart("pr", "agent", []ReviewTemplate{{"a", "b"}}, 80, 24)
	if done, start := c.Update(tea.KeyPressMsg{Code: tea.KeyEscape}); !done || start {
		t.Error("esc should cancel")
	}
}

// Tab moves the focus between the choices and the notes; neither key line widens the card.
func TestTabSwitchesTheReviewCardBetweenItsChoicesAndItsNotes(t *testing.T) {
	r := NewVerdict("pr", "who", 120, 40)
	wide := len(strings.Split(r.View().Content, "\n")[0])
	r.Update(reviewTab)
	r.Update(reviewSpace)
	if got := string(r.notes); got != " " {
		t.Errorf("space in the notes typed %q, want a space", got)
	}
	if got := len(strings.Split(r.View().Content, "\n")[0]); got != wide {
		t.Errorf("the card's top row is %d bytes in the notes, %d in the choices: the card resized", got, wide)
	}
	r.Update(reviewTab)
	r.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	r.Update(reviewSpace)
	if choice, _ := r.Result(); choice != 1 || string(r.notes) != " " {
		t.Errorf("tab back, down, space: choice %d, notes %q; want Approve with the space kept", choice, string(r.notes))
	}
}

func TestTheVerdictCardOffersGitHubsThreeVerdictsAndNeedsTextForTwo(t *testing.T) {
	v := NewVerdict("#3975 Move cloud accounts · @dana", "Posts to GitHub as your gh user", 120, 40)
	out := plain(v.View().Content)
	for _, want := range []string{"Submit a review", "Verdict", "● Comment", "○ Approve", "○ Request changes", "Comment",
		"required for Comment and Request changes", "Submit", "Cancel", "↑↓ move · space pick · tab comment", "↵ submit"} {
		if !strings.Contains(out, want) {
			t.Errorf("the verdict card lacks %q:\n%s", want, out)
		}
	}
	if done, _ := v.Update(tea.KeyPressMsg{Code: tea.KeyEnter}); done {
		t.Fatal("an empty comment was submitted")
	}
	if !strings.Contains(plain(v.View().Content), "GitHub needs a comment for comment") {
		t.Errorf("no reason shown:\n%s", plain(v.View().Content))
	}
	v.Update(tea.KeyPressMsg{Code: 'o', Text: "o"})
	if strings.Contains(plain(v.View().Content), "GitHub needs") {
		t.Error("typing did not clear the warning")
	}
	a := NewVerdict("pr", "who", 120, 40)
	a.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	if done, _ := a.Update(tea.KeyPressMsg{Code: tea.KeyEnter}); done {
		t.Error("down then enter submitted: the cursor on Approve is not a pick, and Comment needs text")
	}
	a.Update(reviewSpace)
	if done, submit := a.Update(tea.KeyPressMsg{Code: tea.KeyEnter}); !done || !submit {
		t.Error("approve without text should submit")
	}
	if choice, body := a.Result(); choice != 1 || body != "" {
		t.Errorf("result = %d %q", choice, body)
	}
}
