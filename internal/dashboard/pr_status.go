// SPEC: _spec/internal/dashboard/review-requests.puml
package dashboard

import (
	"fmt"
	"slices"
	"strings"

	"github.com/proveo-ca/proveo/internal/ui"
)

// checkItem is one entry of gh's statusCheckRollup: a check run (status, conclusion) or a commit status (state).
type checkItem struct {
	Typename                                 string `json:"__typename"`
	Name, Context, Status, Conclusion, State string
}

// prChecks counts a PR's checks by how they ended; FailedNames names the ones that did not pass.
type prChecks struct {
	Failed, Pending, Passed int
	FailedNames             []string
}

// checksOf sorts the rollup: a failure, a timeout, a cancellation or a required action fails; anything unfinished is
// pending; a success, a skip or a neutral result passes.
func checksOf(items []checkItem) prChecks {
	var c prChecks
	for _, it := range items {
		name := safeText(firstNonEmpty(it.Name, it.Context, "a check"))
		switch outcome := firstNonEmpty(it.Conclusion, it.State); outcome {
		case "FAILURE", "ERROR", "TIMED_OUT", "CANCELLED", "ACTION_REQUIRED", "STARTUP_FAILURE":
			c.Failed++
			if outcome != "FAILURE" && outcome != "ERROR" {
				name += " (" + strings.ToLower(strings.ReplaceAll(outcome, "_", " ")) + ")"
			}
			if !slices.Contains(c.FailedNames, name) {
				c.FailedNames = append(c.FailedNames, name)
			}
		case "PENDING", "EXPECTED":
			c.Pending++
		case "":
			if it.Status != "" && it.Status != "COMPLETED" {
				c.Pending++
			} else {
				c.Passed++
			}
		default:
			c.Passed++
		}
	}
	return c
}

// statuses are what stands between a PR and a merge, in its tone: draft, conflicts, errors, checks running; ready
// when nothing does; checking conflicts while GitHub has not computed mergeability.
func (r ReviewRequest) statuses() []string {
	var out []string
	if r.Draft {
		out = append(out, muted.Render("draft"))
	}
	if r.Mergeable == "CONFLICTING" {
		out = append(out, errorText.Render("conflicts"))
	}
	switch c := r.Checks; {
	case c.Failed > 0:
		out = append(out, errorText.Render(fmt.Sprintf("errors: %d %s failed", c.Failed, plural(c.Failed, "check", "checks"))))
	case c.Pending > 0:
		out = append(out, warnText.Render("checks running"))
	}
	switch {
	case len(out) > 0:
	case r.Mergeable == "MERGEABLE":
		out = append(out, successText.Render("ready"))
	default:
		out = append(out, muted.Render("checking conflicts"))
	}
	return out
}

func (r ReviewRequest) statusLine() string { return strings.Join(r.statuses(), muted.Render(" · ")) }

// line is "1 failed · 3 running · 21 passed" for the details card.
func (c prChecks) line() string {
	var parts []string
	if c.Failed > 0 {
		parts = append(parts, errorText.Render(fmt.Sprintf("%d failed", c.Failed)))
	}
	if c.Pending > 0 {
		parts = append(parts, warnText.Render(fmt.Sprintf("%d running", c.Pending)))
	}
	if c.Passed > 0 {
		parts = append(parts, muted.Render(fmt.Sprintf("%d passed", c.Passed)))
	}
	if len(parts) == 0 {
		return muted.Render("none reported")
	}
	return strings.Join(parts, muted.Render(" · "))
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// reviewItem is one entry of gh's latestReviews: a reviewer and the state of their latest review.
type reviewItem struct {
	Author struct{ Login string }
	State  string
}

// prReviews are a PR's reviewers by the state of their latest review.
type prReviews struct {
	Approved, ChangesRequested, Commented []string
}

// verdictsOf are a PR's reviewers by their latest opinion: an approval or a change request outlives a later comment,
// and a reviewer who only commented counts as commented. Without opinionated reviews, latest stands in.
func verdictsOf(latest, opinionated []reviewItem) prReviews {
	if len(opinionated) == 0 {
		opinionated = latest
	}
	var r prReviews
	opined := map[string]bool{}
	for _, it := range opinionated {
		who := safeText(it.Author.Login)
		switch {
		case who == "":
		case it.State == "APPROVED":
			r.Approved, opined[who] = append(r.Approved, who), true
		case it.State == "CHANGES_REQUESTED":
			r.ChangesRequested, opined[who] = append(r.ChangesRequested, who), true
		}
	}
	for _, it := range latest {
		if who := safeText(it.Author.Login); who != "" && !opined[who] && it.State == "COMMENTED" && !slices.Contains(r.Commented, who) {
			r.Commented = append(r.Commented, who)
		}
	}
	return r
}

func reviewsOf(items []reviewItem) prReviews { return verdictsOf(items, nil) }

// byWhom is "@a", or "@a +2" when more share the state.
func byWhom(who []string) string {
	if len(who) == 0 {
		return ""
	}
	s := "@" + who[0]
	if len(who) > 1 {
		s += fmt.Sprintf(" +%d", len(who)-1)
	}
	return s
}

var (
	approvedChip = chipStyle.Foreground(hexColor(ui.ColorSuccess))
	changesChip  = chipStyle.Foreground(hexColor(ui.ColorWarn))
)

// prVerdict is what one PR's reviewers decided: GitHub's review decision and each reviewer's latest opinion.
type prVerdict struct {
	decision string
	reviews  prReviews
}

func (v prVerdict) changes() bool {
	return len(v.reviews.ChangesRequested) > 0 || v.decision == "CHANGES_REQUESTED"
}
func (v prVerdict) approved() bool { return len(v.reviews.Approved) > 0 || v.decision == "APPROVED" }

// verdictChip rides a card's top edge once reviewers spoke on its PRs: changes requested on any of them, else
// approved when every one is, by the reviewers who approved them all or, when none did, by every approver.
func (m *dashModel) verdictChip(vs ...prVerdict) string {
	text, style := "", approvedChip
	switch {
	case len(vs) == 0:
	case slices.ContainsFunc(vs, prVerdict.changes):
		var who []string
		for _, v := range vs {
			for _, w := range v.reviews.ChangesRequested {
				if !slices.Contains(who, w) {
					who = append(who, w)
				}
			}
		}
		text, style = "Changes requested", changesChip
		if len(who) > 0 {
			text += " by " + byWhom(who)
		}
	case !slices.ContainsFunc(vs, func(v prVerdict) bool { return !v.approved() }):
		text = "✓ Approved"
		if who := approvers(vs); len(who) > 0 {
			text += " by " + byWhom(who)
		}
	}
	if text == "" {
		return ""
	}
	if m.glyphs == ui.GlyphsASCII || m.glyphs == ui.GlyphsOff {
		return muted.Render("[" + strings.TrimPrefix(text, "✓ ") + "]")
	}
	return style.Render(" " + text + " ")
}

// approvers are the reviewers who approved every PR, else everyone who approved one.
func approvers(vs []prVerdict) []string {
	var all, every []string
	for _, w := range vs[0].reviews.Approved {
		if !slices.ContainsFunc(vs[1:], func(v prVerdict) bool { return !slices.Contains(v.reviews.Approved, w) }) {
			every = append(every, w)
		}
	}
	for _, v := range vs {
		for _, w := range v.reviews.Approved {
			if !slices.Contains(all, w) {
				all = append(all, w)
			}
		}
	}
	if len(every) > 0 {
		return every
	}
	return all
}

var closedChip = chipStyle.Foreground(hexColor(ui.ColorMuted))

// settledState is how the PRs a task card speaks for ended: MERGED when none is open and one merged, CLOSED when every
// one closed unmerged; "" while one is open, its state is unknown, or no PR is known. A stack is open PRs.
func (m *dashModel) settledState(t Task) string {
	var states []string
	switch _, isReview := reviewPR(t); {
	case isReview:
		if p, ok := m.beat.gh.pull(t.Ticket); ok {
			states = append(states, p.State)
		}
	case len(m.stackFor(t)) > 1:
		return ""
	default:
		for _, p := range m.metadata[metadataKey(t)].allPRs() {
			states = append(states, p.State)
		}
	}
	settled := ""
	for _, s := range states {
		switch s {
		case "MERGED":
			settled = s
		case "CLOSED":
			settled = firstNonEmpty(settled, s)
		default:
			return ""
		}
	}
	return settled
}

// settledChip rides a card's top edge once its PRs settled: Merged, or Closed when none merged.
func (m *dashModel) settledChip(state string) string {
	text, style := "Merged", approvedChip
	if state == "CLOSED" {
		text, style = "Closed", closedChip
	}
	if m.glyphs == ui.GlyphsASCII || m.glyphs == ui.GlyphsOff {
		return muted.Render("[" + text + "]")
	}
	return style.Render(" " + text + " ")
}

// taskChip is a task card's edge chip: how its PRs settled, else what their reviewers decided.
func (m *dashModel) taskChip(t Task) string {
	if s := m.settledState(t); s != "" {
		return m.settledChip(s)
	}
	return m.verdictChip(m.taskVerdicts(t)...)
}

// reviewChip rides a review request's top edge when someone already reviewed it: changes requested before an approval.
func (m *dashModel) reviewChip(r ReviewRequest) string {
	return m.verdictChip(prVerdict{r.Decision, r.Reviews})
}

// taskVerdicts are the PRs a task card speaks for: the PR a review run reviews, else the task's stack, else its
// branches' PRs that are not closed unmerged.
func (m *dashModel) taskVerdicts(t Task) []prVerdict {
	if _, isReview := reviewPR(t); isReview {
		if p, ok := m.beat.gh.pull(t.Ticket); ok {
			return []prVerdict{{p.Decision, p.Reviews}}
		}
		return nil
	}
	var out []prVerdict
	if stack := m.stackFor(t); len(stack) > 1 {
		for _, s := range stack {
			out = append(out, prVerdict{s.Decision, s.Reviews})
		}
		return out
	}
	for _, p := range m.metadata[metadataKey(t)].allPRs() {
		if p.State != "CLOSED" {
			out = append(out, prVerdict{p.Review, p.Reviews})
		}
	}
	return out
}

// line is "approved by @a · changes requested by @b · 2 commented" for the details card.
func (rv prReviews) line() string {
	var parts []string
	if len(rv.Approved) > 0 {
		parts = append(parts, successText.Render("approved by @"+strings.Join(rv.Approved, ", @")))
	}
	if len(rv.ChangesRequested) > 0 {
		parts = append(parts, warnText.Render("changes requested by @"+strings.Join(rv.ChangesRequested, ", @")))
	}
	if n := len(rv.Commented); n > 0 {
		parts = append(parts, muted.Render(fmt.Sprintf("%d commented", n)))
	}
	if len(parts) == 0 {
		return muted.Render("none yet")
	}
	return strings.Join(parts, muted.Render(" · "))
}
