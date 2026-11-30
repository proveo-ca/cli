// SPEC: _spec/internal/choiceui/wireframe.puml (MODEL ROW BEST-MODEL LIST)
package run

import (
	"slices"
	"testing"

	"github.com/proveo-ca/proveo/internal/choiceui"
)

func cloudModelRow() choiceui.Row {
	return choiceui.Row{Label: rowModel, Options: []string{modelAPIKeys, modelPlan, "Inkling", "Qwen 3.8"}, Cols: []int{0, 1, 2, 3}}
}

func TestTheCloudCellsOfferTheBestModelsAndDefault(t *testing.T) {
	p := &Params{Target: "claudecode"}
	r := cloudModelRow()
	p.attachBestModels(&r, nil)
	want := []string{"default", "claude-fable-5-2 · TB 4.0 #1 · Vals Index #1"}
	for _, cell := range []int{0, 1} {
		m := r.Lists[cell]
		if m == nil || !m.Radio || m.Cell != cell || !slices.Equal(m.Options, want) || !slices.Equal(m.On, []bool{true, false}) {
			t.Fatalf("cell %d list = %+v; want %q with default on", cell, m, want)
		}
		if m.Help[want[1]] == "" {
			t.Errorf("cell %d: the pick has no help line", cell)
		}
	}
	if r.Lists[2] != nil || r.Lists[3] != nil {
		t.Error("a local model cell opened a best-model list")
	}
	form := &choiceui.Form{Rows: []choiceui.Row{r}}
	p.applyBestModel(form, modelPlan)
	if p.Model != "" {
		t.Errorf("default under plan set --model %q", p.Model)
	}
	form.Rows[0].Lists[0].On = []bool{false, true}
	p.applyBestModel(form, modelAPIKeys)
	if p.Model != "claude-fable-5-2" {
		t.Errorf("the Terminal-Bench pick under API keys set --model %q", p.Model)
	}
}

func TestAnExplicitModelLeadsTheList(t *testing.T) {
	p := &Params{Target: "claudecode", Model: "claude-opus-5-5"}
	r := cloudModelRow()
	p.attachBestModels(&r, nil)
	m := r.Lists[0]
	if m == nil || m.Options[0] != "--model claude-opus-5-5" || !m.On[0] {
		t.Fatalf("list = %+v; --model leads and stays chosen", m)
	}
	p.applyBestModel(&choiceui.Form{Rows: []choiceui.Row{r}}, modelAPIKeys)
	if p.Model != "claude-opus-5-5" {
		t.Errorf("--model became %q", p.Model)
	}
	q := &Params{Target: "claudecode", Model: "claude-fable-5-2"}
	r = cloudModelRow()
	q.attachBestModels(&r, nil)
	if m := r.Lists[0]; m.Options[0] != "default" || !m.On[1] {
		t.Errorf("list = %+v; a --model that is a pick ticks that pick", m)
	}
}

func TestOpencodeRanksOnlyTheProvidersItHasKeysFor(t *testing.T) {
	p := &Params{Target: "opencode"}
	r := cloudModelRow()
	p.attachBestModels(&r, []string{"google"})
	want := []string{"default", "google/gemini-4-carbon · TB 4.0 #6", "google/gemini-4-neon · Vals Index #3"}
	if m := r.Lists[0]; m == nil || !slices.Equal(m.Options, want) {
		t.Errorf("opencode list = %+v; want %q", m, want)
	}
	for _, target := range []string{"hermes", "cursor"} {
		r := cloudModelRow()
		(&Params{Target: target}).attachBestModels(&r, []string{"anthropic"})
		if len(r.Lists) != 0 {
			t.Errorf("%s got a best-model list: %+v", target, r.Lists)
		}
	}
}
