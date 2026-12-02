// SPEC: _spec/internal/dashboard/pr-stacks.puml
package dashboard

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/proveo-ca/proveo/internal/ui"
)

// acmeStack is five open PRs, each based on the head of the one before, and one PR on its own.
func acmeStack() []ReviewRequest {
	pr := func(n int, head, base, title string) ReviewRequest {
		return ReviewRequest{Number: n, URL: "https://github.com/acme/api/pull/" + strconv.Itoa(n), Title: title,
			Head: head, Base: base, Mergeable: "MERGEABLE", Files: []string{"api/" + head + ".go"}, Additions: 10, Deletions: 2}
	}
	prs := []ReviewRequest{
		pr(135, "docs", "wiring", "Docs and dashboards"),
		pr(131, "limiter", "main", "Extract limiter interface"),
		pr(133, "keys", "bucket", "Per-account keys"),
		pr(140, "unrelated", "main", "Bump the linter"),
		pr(132, "bucket", "limiter", "Redis token bucket"),
		pr(134, "wiring", "keys", "Billing API wiring"),
	}
	prs[0].Draft = true
	prs[2].Mergeable = "CONFLICTING"
	prs[2].Files = []string{"api/limiter/keys.go", "api/router.go"}
	prs[5].Checks = prChecks{Failed: 1}
	prs[1].Decision = "APPROVED"
	return prs
}

func TestAStackIsTheChainOfBasesBaseFirst(t *testing.T) {
	t.Parallel()
	numbers := func(rs []ReviewRequest) []int {
		var out []int
		for _, r := range rs {
			out = append(out, r.Number)
		}
		return out
	}
	for _, from := range []int{131, 133, 135} {
		if got := numbers(stackOf(acmeStack(), from, defaultStackBases)); !slices.Equal(got, []int{131, 132, 133, 134, 135}) {
			t.Errorf("from #%d the stack reads %v", from, got)
		}
	}
	if got := stackOf(acmeStack(), 140, defaultStackBases); got != nil {
		t.Errorf("a PR on its own is no stack: %v", numbers(got))
	}
	forked := append(acmeStack(), ReviewRequest{Number: 139, Head: "fork", Base: "keys"})
	if got := numbers(stackOf(forked, 131, defaultStackBases)); !slices.Equal(got, []int{131, 132, 133, 134, 135}) {
		t.Errorf("where two PRs build on one head the lower number continues the stack: %v", got)
	}
}

func TestAStackComesFromTheBeatsOpenListWithEveryPRsThreads(t *testing.T) {
	const thread = `{"reviewThreads":{"nodes":[{"isResolved":false,"isOutdated":false,"path":"api/bucket.go","line":4,
		"comments":{"nodes":[{"body":"Why Redis?","url":"u","author":{"login":"spolk","__typename":"User","name":"Spencer Polk"}}]}}]}}`
	asked := fakeGitHub(t, func(q string) string {
		parts := map[string]string{
			strings.Join(aliasOf(t, q, "direction: DESC}) { nodes { ...edge"), "."): `{"nodes":[
				{"number":132,"url":"https://github.com/acme/api/pull/132","headRefName":"bucket","baseRefName":"limiter"},
				{"number":131,"url":"https://github.com/acme/api/pull/131","headRefName":"limiter","baseRefName":"main"}]}`,
			strings.Join(aliasOf(t, q, "direction: ASC}) { nodes { ...edge"), "."): `{"nodes":[]}`,
		}
		if strings.Contains(q, "pullRequest(number: 131)") {
			parts[strings.Join(aliasOf(t, q, "pullRequest(number: 131)"), ".")] =
				`{"number":131,"url":"https://github.com/acme/api/pull/131","headRefName":"limiter","baseRefName":"main","reviewThreads":{"nodes":[]}}`
		}
		parts[strings.Join(aliasOf(t, q, "pullRequest(number: 132)"), ".")] =
			`{"number":132,"url":"https://github.com/acme/api/pull/132","headRefName":"bucket","baseRefName":"limiter",` + thread[1:]
		return answerOf(parts)
	})
	d := emptyDemand()
	d.pull("https://github.com/acme/api/pull/132", true)
	s := fetchGitHub(nil, d, sampleNow)
	stack := s.stackFor("https://github.com/acme/api/pull/132", defaultStackBases)
	if len(stack) != 2 || stack[0].Number != 131 || len(stack[1].threads) != 1 || stack[1].threads[0].author != "Spencer Polk" {
		t.Fatalf("stack = %+v", stack)
	}
	for _, s := range stack {
		d.pull(s.URL, true)
	}
	if !d.coldIn(s, nil) {
		t.Fatal("the PR below, found by the walk, waits for the next beat")
	}
	s = fetchGitHub(s, d, sampleNow)
	if len(*asked) != 2 || !strings.Contains((*asked)[1], "pullRequest(number: 131) { ...card ...threads }") || d.coldIn(s, nil) {
		t.Errorf("the second beat reads every PR of the stack with its threads:\n%s", (*asked)[len(*asked)-1])
	}
}

// stackedModel is the sample dashboard whose selected task works on the top of the acme stack.
func stackedModel(t *testing.T) (*dashModel, Task) {
	t.Helper()
	m := sampleModel(150, 48, ui.GlyphsSafe)
	m.Binary = "/usr/local/bin/proveo"
	parent := m.data.Tasks[m.selected]
	var stack []stackPR
	for _, r := range stackOf(acmeStack(), 135, defaultStackBases) {
		s := stackPR{ReviewRequest: r}
		if r.Number == 133 {
			s.threads = []comment{{path: "api/limiter/keys.go", line: 42, pos: -1, author: "Spencer Polk", body: "Key by account.", url: r.URL + "#r1"}}
		}
		stack = append(stack, s)
	}
	meta := taskMetadata{id: parent.ID, key: metadataKey(parent), stack: stack, at: time.Now()}
	m.metadata[meta.key] = meta
	m.seedStack(meta)
	return m, parent
}

func TestAStackedCardUnfoldsIntoItsPRsAndScopesEachOne(t *testing.T) {
	m, parent := stackedModel(t)
	out := ansi.Strip(m.View().Content)
	for _, want := range []string{"▸ ▮▮▮▮▯ ◆1  1 conflicts · 1 CI failed", "␣ unfold 5 PRs"} {
		if !strings.Contains(out, want) {
			t.Errorf("the folded card lacks %q:\n%s", want, out)
		}
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	out = ansi.Strip(m.View().Content)
	for _, want := range []string{"▾ ▮▮▮▮▯ ◆1  1 conflicts · 1 CI failed · 1 draft · 1 ready · 1 approved", "✓ Extract limiter interface", "#131", "3/5", "× Per-account keys", "keys → #132 bucket", "2 files · +10 -2  ◆1", "↵ agentic review", "← → PR"} {
		if !strings.Contains(out, want) {
			t.Errorf("the deck lacks %q:\n%s", want, out)
		}
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	if c := m.task(); c.Review == nil || c.Review.Number != 131 || c.stackBase != 0 || c.stackParent != parent.ID {
		t.Fatalf("→ selects the bottom PR as a task of its own: %+v", c)
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	m.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	c := m.task()
	if c.Review.Number != 133 || c.stackBase != 132 {
		t.Fatalf("the third PR diffs from the second: %+v", c)
	}
	if cs := m.commentsOf(c); len(cs) != 1 || cs[0].author != "Spencer Polk" {
		t.Errorf("#133's comments are its own threads: %+v", cs)
	}
	foot := ansi.Strip(m.footer(150))
	for _, want := range []string{"↵ Agentic review", "o on GitHub", "␣ fold"} {
		if !strings.Contains(foot, want) {
			t.Errorf("the footer lacks %q: %s", want, foot)
		}
	}
	var opened string
	m.opener = func(p string) error { opened = p; return nil }
	if _, cmd := m.Update(tea.KeyPressMsg{Code: 'o', Text: "o"}); cmd != nil {
		m.Update(cmd())
	}
	if opened != "https://github.com/acme/api/pull/133" {
		t.Errorf("o opened %q", opened)
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if !showing[*formOverlay](m) {
		t.Error("↵ on a stacked PR starts its agentic review")
	}
	m.overlays = nil
	m.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	m.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	m.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	m.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	if m.stackAt != -1 || m.task().ID != parent.ID {
		t.Errorf("← past the bottom PR selects the card again: at %d", m.stackAt)
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	if m.unfolded[parent.ID] || strings.Contains(ansi.Strip(m.View().Content), "#131 Extract limiter") {
		t.Error("space folds the deck away")
	}
}

func TestAStackedPRTakesOnlyTheReportCommentsOnItsFiles(t *testing.T) {
	t.Parallel()
	parent := Task{ID: "p", Agent: "claudecode", Notes: annotations{reviewer: "Fable 5.2", comments: []comment{
		{path: "api/router.go", line: 3}, {path: "api/bucket.go", line: 9}}}}
	stack := []stackPR{{ReviewRequest: acmeStack()[1]}, {ReviewRequest: acmeStack()[2]}}
	c := stackView(parent, stack, 1)
	if len(c.Notes.comments) != 1 || c.Notes.comments[0].path != "api/router.go" || c.Notes.reviewer != "Fable 5.2" || c.Phase != "2/2" {
		t.Errorf("#133 keeps the router comment only: %+v", c)
	}
}

func TestTheGraphDrawsAStackAsAChainIntoItsTask(t *testing.T) {
	m, parent := stackedModel(t)
	meta := m.metadata[metadataKey(parent)]
	meta.prs = []prInfo{{Number: 135, Head: "docs", Base: "wiring"}}
	m.metadata[meta.key] = meta
	got := edgeNames(m)
	for _, want := range []string{"pr:131 → pr:132", "pr:133 → pr:134", "pr:134 → " + parent.ID} {
		if !slices.Contains(got, want) {
			t.Errorf("no edge %s in %q", want, got)
		}
	}
}

func TestAStackedPRsChangesStartAtThePRBelowIt(t *testing.T) {
	dir := t.TempDir()
	run := func(wd string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = wd
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(wd, name string) {
		if err := os.WriteFile(filepath.Join(wd, name), []byte(name+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	origin, work := filepath.Join(dir, "origin"), filepath.Join(dir, "work")
	run(dir, "init", "-q", "-b", "main", origin)
	run(origin, "config", "user.email", "t@example.com")
	run(origin, "config", "user.name", "T")
	write(origin, "keep.go")
	run(origin, "add", "-A")
	run(origin, "commit", "-qm", "base")
	run(dir, "clone", "-q", origin, work)
	run(origin, "checkout", "-q", "-b", "limiter")
	write(origin, "limiter.go")
	run(origin, "add", "-A")
	run(origin, "commit", "-qm", "#131")
	run(origin, "update-ref", "refs/pull/131/head", "HEAD")
	run(origin, "checkout", "-q", "-b", "bucket")
	write(origin, "bucket.go")
	run(origin, "add", "-A")
	run(origin, "commit", "-qm", "#132")
	run(origin, "update-ref", "refs/pull/132/head", "HEAD")
	run(origin, "checkout", "-q", "main")

	m := sampleModel(120, 40, ui.GlyphsSafe)
	m.CWD = work
	r := ReviewRequest{Number: 132, URL: "https://github.com/acme/api/pull/132", Head: "bucket", Base: "limiter"}
	c := Task{ID: "p#132", Ticket: r.URL, Review: &r, stackParent: "p", stackBase: 131}
	cmd := m.readChanges(c)
	var ev changesEvent
	for _, msg := range runBatch(cmd) {
		if e, ok := msg.(changesEvent); ok {
			ev = e
		}
	}
	if ev.err != nil {
		t.Fatal(ev.err)
	}
	var paths []string
	for _, row := range ev.set.Rows {
		paths = append(paths, row.Path)
	}
	if !slices.Equal(paths, []string{"bucket.go"}) {
		t.Errorf("#132 changes only bucket.go on top of #131, got %v (base %s)", paths, ev.set.Base)
	}
}

// runBatch runs a command and every command a batch holds, returning their messages.
func runBatch(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	switch msg := cmd().(type) {
	case tea.BatchMsg:
		var out []tea.Msg
		for _, c := range msg {
			if _, tick := c().(loadTickEvent); !tick {
				out = append(out, runBatch(c)...)
			}
		}
		return out
	default:
		return []tea.Msg{msg}
	}
}

func TestEveryUnfoldedDeckFrameFillsTheTerminal(t *testing.T) {
	for _, size := range breakpointGrid {
		m, _ := stackedModel(t)
		m.width, m.height = size[0], size[1]
		m.Update(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
		m.Update(tea.KeyPressMsg{Code: tea.KeyRight})
		lines := strings.Split(m.View().Content, "\n")
		if len(lines) != size[1] {
			t.Fatalf("%dx%d: %d rows", size[0], size[1], len(lines))
		}
		for i, l := range lines {
			if got := ansi.StringWidth(l); got != size[0] {
				t.Errorf("%dx%d row %d is %d cells: %q", size[0], size[1], i, got, ansi.Strip(l))
			}
		}
	}
}

func TestAnUnfoldedStackCardSpansItsRow(t *testing.T) {
	m, _ := stackedModel(t)
	m.Update(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	const w = 100
	for _, row := range m.renderTasks(w, 60) {
		if plain := strings.TrimRight(ansi.Strip(row), " "); strings.Contains(plain, "Persist instance history") {
			if ansi.StringWidth(plain) != w || !strings.HasSuffix(plain, "│") {
				t.Errorf("the unfolded card is %d of %d cells: %q", ansi.StringWidth(plain), w, plain)
			}
			return
		}
	}
	t.Fatal("no stacked card drawn")
}

func TestAStackStopsBeforeALongLivedBase(t *testing.T) {
	t.Parallel()
	prs := append(acmeStack(), ReviewRequest{Number: 120, Head: "release/v2026.11", Base: "main", Title: "Release v2026.11"})
	for i := range prs {
		if prs[i].Number == 131 {
			prs[i].Base = "release/v2026.11"
		}
	}
	var got []int
	for _, r := range stackOf(prs, 133, defaultStackBases) {
		got = append(got, r.Number)
	}
	if !slices.Equal(got, []int{131, 132, 133, 134, 135}) {
		t.Errorf("the release PR is the stack's base, not part of it: %v", got)
	}
	if s := stackOf(prs, 133, []string{"main"}); len(s) != 6 || s[0].Number != 120 {
		t.Errorf("with only main as a base the release PR joins the stack: %d PRs", len(s))
	}
	if isBase("feature/x", defaultStackBases) || !isBase("release/v1", defaultStackBases) {
		t.Error("release/* is a base; a feature branch is not")
	}
}

func TestDashboardYmlSetsTheStackBases(t *testing.T) {
	m := sampleModel(120, 40, ui.GlyphsSafe)
	m.Home = t.TempDir()
	if got := m.stackBases(); !slices.Equal(got, defaultStackBases) {
		t.Fatalf("with no file the defaults hold: %v", got)
	}
	body := "stacks:\n  bases: [main, \"release/*\", \"hotfix/*\"]\n"
	if err := os.WriteFile(filepath.Join(m.Home, dashboardConfigFile), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := m.stackBases(); !slices.Equal(got, []string{"main", "release/*", "hotfix/*"}) {
		t.Errorf("dashboard.yml's stacks.bases replace the defaults: %v", got)
	}
}

func TestAStackedCardOffersSpaceWhereFilesWas(t *testing.T) {
	m, parent := stackedModel(t)
	if got := ansi.Strip(m.cardActions(parent, true, 60)); !strings.Contains(got, "t details   ␣ unfold") || strings.Contains(got, "f files") {
		t.Errorf("folded = %q", got)
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	if got := ansi.Strip(m.cardActions(parent, true, 60)); !strings.Contains(got, "␣ fold") {
		t.Errorf("unfolded = %q", got)
	}
	if card := ansi.Strip(strings.Join(m.deckCard(parent, m.stackFor(parent), 0, true, 60), "\n")); strings.Contains(card, "f files") {
		t.Errorf("a PR card no longer offers f files:\n%s", card)
	}
}
