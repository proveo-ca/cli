// SPEC: _spec/internal/choiceui/wireframe.puml (MODEL ROW BEST-MODEL LIST), _spec/internal/vals/best-models.puml
package run

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/proveo-ca/proveo/internal/choiceui"
	"github.com/proveo-ca/proveo/internal/vals"
)

const modelDefault = "default"

// valsFeed is the leaderboard feed the model row ranks picks on, read once per process.
var valsFeed = sync.OnceValue(func() vals.Feed {
	return vals.NewLoader(filepath.Join(StateDir(), "vals")).Load(context.Background())
})

// attachBestModels gives the model row's API keys and plan cells a one-choice list: the run's model, then each distinct pick.
func (p *Params) attachBestModels(r *choiceui.Row, detected []string) {
	feed := valsFeed()
	picks := vals.Picks(feed, p.Target, detected)
	if len(picks) == 0 {
		return
	}
	first, firstFlag := modelDefault, ""
	help := map[string]string{modelDefault: "proveo passes no --model: the harness keeps its own or the account's default"}
	if p.Model != "" && !slices.ContainsFunc(picks, func(k vals.Pick) bool { return k.Flag == p.Model }) {
		first, firstFlag = "--model "+p.Model, p.Model
		help[first] = "from --model: proveo passes --model " + p.Model
	}
	options, flags := []string{first}, map[string]string{first: firstFlag}
	var order []string
	byFlag := map[string][]vals.Pick{}
	for _, k := range picks {
		if _, seen := byFlag[k.Flag]; !seen {
			order = append(order, k.Flag)
		}
		byFlag[k.Flag] = append(byFlag[k.Flag], k)
	}
	on := []bool{true}
	for _, flag := range order {
		label, line := flag, []string{}
		for _, k := range byFlag[flag] {
			label += " · " + strings.Replace(k.Badge(), vals.TerminalBench+" ", "TB ", 1)
			line = append(line, fmt.Sprintf("#%d on %s (%.2f%%, updated %s)", k.Rank, k.Board, k.Score, k.Updated))
		}
		options, flags[label] = append(options, label), flag
		help[label] = strings.Join(line, " · ") + " · same as --model " + flag + " · Vals AI feed from " + feed.Source
		on = append(on, flag == p.Model)
	}
	if slices.Contains(on[1:], true) {
		on[0] = false
	}
	p.bestFlags = flags
	if r.Lists == nil {
		r.Lists = map[int]*choiceui.More{}
	}
	for _, source := range []string{modelAPIKeys, modelPlan} {
		if cell := slices.Index(r.Options, source); cell >= 0 {
			r.Lists[cell] = &choiceui.More{Cell: cell, Radio: true, Options: slices.Clone(options), On: slices.Clone(on), Help: help}
		}
	}
}

// applyBestModel sets --model from the list under the chosen cloud cell; a local model or no list leaves it.
func (p *Params) applyBestModel(form *choiceui.Form, source string) {
	if source != modelAPIKeys && source != modelPlan {
		return
	}
	for _, r := range form.Rows {
		if r.Label != rowModel {
			continue
		}
		cell := slices.Index(r.Options, source)
		if flag, ok := p.bestFlags[form.ListChoice(rowModel, cell)]; ok && cell >= 0 {
			p.Model = flag
		}
		return
	}
}
