// SPEC: _spec/internal/dashboard/provider-heartbeat.puml
package dashboard

import (
	"encoding/json"
	"errors"
	"net/http"
	"os/exec"
	"regexp"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/proveo-ca/proveo/internal/schedule"
	"github.com/proveo-ca/proveo/internal/ui"
)

// ghCardsJSON turns `gh pr list --json` rows into the GraphQL nodes cardFragment reads.
func ghCardsJSON(t *testing.T, list string) string {
	t.Helper()
	var rows []map[string]any
	if err := json.Unmarshal([]byte(list), &rows); err != nil {
		t.Fatal(err)
	}
	nodes := func(v any) map[string]any {
		if v == nil {
			v = []any{}
		}
		return map[string]any{"nodes": v}
	}
	for _, r := range rows {
		r["files"], r["latestReviews"] = nodes(r["files"]), nodes(r["latestReviews"])
		r["latestOpinionatedReviews"] = nodes(r["latestOpinionatedReviews"])
		r["commits"] = nodes([]any{map[string]any{"commit": map[string]any{"statusCheckRollup": map[string]any{
			"contexts": nodes(r["statusCheckRollup"])}}}})
		delete(r, "statusCheckRollup")
		if r["state"] == nil {
			r["state"] = "OPEN"
		}
	}
	out, _ := json.Marshal(map[string]any{"nodes": rows})
	return string(out)
}

// cardJSON is the i-th card of a `gh pr list --json` fixture, with extra fields such as reviewThreads.
func cardJSON(t *testing.T, list string, i int, extra string) string {
	t.Helper()
	var v struct{ Nodes []json.RawMessage }
	if err := json.Unmarshal([]byte(ghCardsJSON(t, list)), &v); err != nil {
		t.Fatal(err)
	}
	card := string(v.Nodes[i])
	if extra != "" {
		card = strings.TrimSuffix(card, "}") + "," + extra + "}"
	}
	return card
}

// snapWith is an empty snapshot in which dir is slug's checkout.
func snapWith(dir, slug string) *ghSnapshot {
	s := (*ghSnapshot)(nil).clone()
	s.slugs[dir] = slug
	return s
}

// fakeGitHub answers each beat's query with answer, and points every checkout at acme/app.
func fakeGitHub(t *testing.T, answer func(query string) string) *[]string {
	t.Helper()
	var asked []string
	path, run, slug := ghPath, ghGraphQL, repoSlug
	t.Cleanup(func() { ghPath, ghGraphQL, repoSlug = path, run, slug })
	ghPath = func() error { return nil }
	repoSlug = func(string) string { return "acme/app" }
	ghGraphQL = func(body []byte) ([]byte, error) {
		var v struct{ Query string }
		if err := json.Unmarshal(body, &v); err != nil {
			t.Fatal(err)
		}
		asked = append(asked, v.Query)
		return []byte(answer(v.Query)), nil
	}
	return &asked
}

var aliasRE = regexp.MustCompile(`(?:^|[ {])([aqr]\d+): `)

// aliasOf is the alias path of the first field whose text holds needle: "q0", or "r0.a1" inside a repository block.
func aliasOf(t *testing.T, query, needle string) []string {
	t.Helper()
	at := strings.Index(query, needle)
	if at < 0 {
		t.Fatalf("the query lacks %q:\n%s", needle, query)
	}
	ms := aliasRE.FindAllStringSubmatch(query[:at], -1)
	alias := ms[len(ms)-1][1]
	if alias[0] != 'a' {
		return []string{alias}
	}
	for i := len(ms) - 1; i >= 0; i-- {
		if ms[i][1][0] == 'r' {
			return []string{ms[i][1], alias}
		}
	}
	t.Fatalf("no repository holds %q", needle)
	return nil
}

// answerOf nests each alias path's raw JSON into a GraphQL data answer.
func answerOf(parts map[string]string, extra ...string) string {
	data := map[string]any{}
	for path, raw := range parts {
		keys := strings.Split(path, ".")
		node := data
		for _, k := range keys[:len(keys)-1] {
			if _, ok := node[k]; !ok {
				node[k] = map[string]any{}
			}
			node = node[k].(map[string]any)
		}
		node[keys[len(keys)-1]] = json.RawMessage(raw)
	}
	out, _ := json.Marshal(map[string]any{"data": data})
	if len(extra) > 0 {
		return strings.TrimSuffix(string(out), "}") + "," + extra[0] + "}"
	}
	return string(out)
}

func emptyDemand() demand {
	return demand{heads: map[string][]string{}, pulls: map[string]bool{}, searches: map[string]ghSearch{}, linear: map[string]*linDemand{}}
}

// threadsOf128 is threadsJSON's reviewThreads connection.
var threadsOf128 = strings.TrimSuffix(strings.TrimPrefix(threadsJSON, `{"data":{"repository":{"pullRequest":{"reviewThreads":`), "}}}}")

func TestOneBeatAsksGitHubForEveryCardInOneRequest(t *testing.T) {
	asked := fakeGitHub(t, func(q string) string {
		return answerOf(map[string]string{
			strings.Join(aliasOf(t, q, "user-review-requested:@me"), "."): ghCardsJSON(t, ghReviews),
			strings.Join(aliasOf(t, q, `headRefName: "rs-cloud-revoke-reach"`), "."): ghCardsJSON(t,
				`[{"number":3974,"url":"https://github.com/acme/app/pull/3974","state":"OPEN","isDraft":true,"headRefName":"rs-cloud-revoke-reach"}]`),
			strings.Join(aliasOf(t, q, "issue(number: 7)"), "."):          `{"body":"The issue's body"}`,
			strings.Join(aliasOf(t, q, "pullRequest(number: 3975)"), "."): cardJSON(t, ghReviews, 0, `"reviewThreads":`+threadsOf128),
			"rateLimit": `{"limit":5000,"remaining":4990,"resetAt":"2026-12-02T20:00:00Z"}`,
		})
	})
	d := emptyDemand()
	d.reviewDirs = []string{"/repo"}
	d.head("/repo", "rs-cloud-revoke-reach")
	d.pull("https://github.com/acme/app/pull/3975", true)
	d.issues = []string{"https://github.com/acme/app/issues/7"}
	d.searches["github\x00Pull requests"] = ghSearch{dir: "/repo", query: "author:@me"}
	s := fetchGitHub(nil, d, sampleNow)
	if len(*asked) != 1 {
		t.Fatalf("asked %d times; one beat is one request", len(*asked))
	}
	q := (*asked)[0]
	for _, want := range []string{`search(type: ISSUE, first: 30, query: "is:pr is:open user-review-requested:@me repo:acme/app")`,
		`query: "is:pr is:open repo:acme/app author:@me"`, `repository(owner: "acme", name: "app")`,
		`pullRequests(headRefName: "rs-cloud-revoke-reach", first: 10`, "pullRequest(number: 3975) { ...card ...threads }",
		"pullRequests(states: OPEN, first: 100", "fragment card on PullRequest", "fragment edge on PullRequest",
		"fragment threads on PullRequest", "latestOpinionatedReviews", "statusCheckRollup", "rateLimit"} {
		if !strings.Contains(q, want) {
			t.Errorf("the beat's query lacks %q:\n%s", want, q)
		}
	}
	if strings.Count(q, `repository(owner: "acme", name: "app")`) != 1 {
		t.Errorf("one repository block per repository:\n%s", q)
	}
	reviews, ok := s.reviewRequests("/repo")
	if !ok || len(reviews) != 2 || reviews[0].Number != 3976 || reviews[1].Repo != "acme/app" || len(reviews[1].Files) != 2 ||
		reviews[1].Author != "dana" || reviews[1].Checks.Failed != 1 || reviews[1].Reviews.Approved[0] != "kai" {
		t.Errorf("review requests, newest first with repo, files, checks and reviewers: %+v", reviews)
	}
	prs, note := s.prsFor("/repo", []string{"rs-cloud-revoke-reach"})
	if note != "" || len(prs) != 1 || prs[0].label() != "#3974 · draft" {
		t.Errorf("prs = %+v %q", prs, note)
	}
	if cs := s.threadsOf("https://github.com/acme/app/pull/3975"); len(cs) != 2 || cs[0].author != "Spencer Polk" {
		t.Errorf("the PR's review threads ride the same request: %+v", cs)
	}
	if s.issueBody("https://github.com/acme/app/issues/7") != "The issue's body" || s.remaining != 4990 {
		t.Errorf("issue body %q, remaining %d", s.issueBody("https://github.com/acme/app/issues/7"), s.remaining)
	}
	if _, _, ok := s.search("github\x00Pull requests"); !ok {
		t.Error("the picker's search is answered, empty")
	}
	if d.coldIn(s, nil) {
		t.Error("everything asked was answered")
	}
}

func TestPRsComeFromEveryWorkingBranchButNeverAFork(t *testing.T) {
	fakeGitHub(t, func(q string) string {
		return answerOf(map[string]string{
			strings.Join(aliasOf(t, q, `"rs-cloud-accounts-ui"`), "."): ghCardsJSON(t, `[
				{"number":9,"url":"https://github.com/fork/app/pull/9","state":"OPEN","isCrossRepository":true,"headRefName":"rs-cloud-accounts-ui"},
				{"number":3975,"url":"https://github.com/acme/app/pull/3975","state":"OPEN","reviewDecision":"APPROVED","headRefName":"rs-cloud-accounts-ui","createdAt":"2026-11-24T10:00:00Z"}]`),
			strings.Join(aliasOf(t, q, `"rs-cloud-revoke-reach"`), "."): ghCardsJSON(t,
				`[{"number":3974,"url":"https://github.com/acme/app/pull/3974","state":"OPEN","isDraft":true,"headRefName":"rs-cloud-revoke-reach"}]`),
		})
	})
	heads := []string{"rs-cloud-accounts-ui", "rs-cloud-revoke-reach", "proveo/codex-1"}
	d := emptyDemand()
	for _, h := range heads {
		d.head("/repo", h)
	}
	prs, note := fetchGitHub(nil, d, sampleNow).prsFor("/repo", heads)
	if note != "" || len(prs) != 2 || prs[0].Number != 3975 || prs[1].Number != 3974 {
		t.Fatalf("prs = %+v %q; a fork PR must not win and every branch keeps its PR", prs, note)
	}
	if prs[0].label() != "#3975 · approved" || prs[0].Created.IsZero() {
		t.Errorf("label = %q; created %v", prs[0].label(), prs[0].Created)
	}
	ghPath = func() error { return errors.New("no gh") }
	if _, note := fetchGitHub(nil, d, sampleNow).prsFor("/repo", heads); note != "install gh for PR status" {
		t.Errorf("no gh = %q", note)
	}
}

func TestPRsLookAtTheAgentWorktreesFirst(t *testing.T) {
	fakeGuest(t, map[string]string{"/proc/": "work\t/w/dev\trs-cloud-accounts-ui\tabc\n" +
		"nested\t/w/dev/.claude/worktrees/reach\trs-cloud-revoke-reach\tdef\n"})
	heads, _, _ := branchPRs(Task{ID: "x", Sandbox: "codex-1", Workdir: "/w", Guest: true, Branch: "proveo/codex-1", Repo: "/repo"}, "/cwd", nil)
	if want := []string{"rs-cloud-accounts-ui", "rs-cloud-revoke-reach", "proveo/codex-1"}; strings.Join(heads, ",") != strings.Join(want, ",") {
		t.Errorf("heads = %q, want %q", heads, want)
	}
}

func TestAPartialAnswerKeepsWhatGitHubFoundAndForgetsADeletedPR(t *testing.T) {
	prev := snapWith("/repo", "acme/app")
	prev.pulls["https://github.com/acme/app/pull/404"] = ghPull{ReviewRequest: ReviewRequest{Number: 404}}
	fakeGitHub(t, func(q string) string {
		return answerOf(map[string]string{strings.Join(aliasOf(t, q, "pullRequest(number: 404)"), "."): "null"},
			`"errors":[{"type":"NOT_FOUND","message":"Could not resolve to a PullRequest with the number of 404."}]`)
	})
	d := emptyDemand()
	d.pull("https://github.com/acme/app/pull/404", false)
	s := fetchGitHub(prev, d, sampleNow)
	if s.failed || s.note != "" {
		t.Errorf("a partial answer is no failure: %q", s.note)
	}
	if _, ok := s.pull("https://github.com/acme/app/pull/404"); ok || d.coldIn(s, nil) {
		t.Error("a PR GitHub no longer has is forgotten, and answered")
	}
	if _, ok := prev.pull("https://github.com/acme/app/pull/404"); !ok {
		t.Error("a beat never changes the snapshot it copied")
	}
}

func TestAFailedBeatKeepsTheLastAnswerAndSaysWhy(t *testing.T) {
	prev := snapWith("/repo", "acme/app")
	prev.pulls["https://github.com/acme/app/pull/1"] = ghPull{ReviewRequest: ReviewRequest{Number: 1}}
	fakeGitHub(t, func(string) string { return "" })
	ghGraphQL = func([]byte) ([]byte, error) {
		return nil, &exec.ExitError{Stderr: []byte("To get started with GitHub CLI, please run:  gh auth login")}
	}
	d := emptyDemand()
	d.pull("https://github.com/acme/app/pull/1", false)
	s := fetchGitHub(prev, d, sampleNow)
	if !s.failed || s.note != "gh auth login for PR status" {
		t.Errorf("failed %v, note %q", s.failed, s.note)
	}
	if _, ok := s.pull("https://github.com/acme/app/pull/1"); !ok {
		t.Error("a failed beat keeps the last answer")
	}
}

func TestTheHeartbeatBeatsEveryMinuteSlowsAfterThreeIdleMinutesAndRestsAfterFifteen(t *testing.T) {
	t.Parallel()
	now := sampleNow
	cases := []struct {
		idle  time.Duration
		live  bool
		fails int
		want  time.Duration
		rests bool
	}{
		{idle: 0, want: time.Minute},
		{idle: 2 * time.Minute, want: time.Minute},
		{idle: 3 * time.Minute, want: 5 * time.Minute},
		{idle: 14 * time.Minute, want: 5 * time.Minute},
		{idle: 15 * time.Minute, rests: true},
		{idle: 40 * time.Minute, live: true, want: time.Minute},
		{idle: 0, fails: 2, want: 4 * time.Minute},
		{idle: 0, fails: 9, want: 5 * time.Minute},
	}
	for _, c := range cases {
		b := beat{input: now.Add(-c.idle), fails: c.fails}
		d, ok := b.cadence(now, c.live)
		if ok == c.rests || (ok && d != c.want) {
			t.Errorf("idle %v live %v fails %d: %v %v, want %v rests %v", c.idle, c.live, c.fails, d, ok, c.want, c.rests)
		}
	}
	b := beat{input: now, gh: &ghSnapshot{limit: 5000, remaining: 400, reset: now.Add(20 * time.Minute)}}
	if d, _ := b.cadence(now, false); d != 20*time.Minute {
		t.Errorf("under a tenth of GitHub's points the beat waits for the reset: %v", d)
	}
	b = beat{input: now, lin: &linSnapshot{limit: 2500, remaining: 100, reset: now.Add(30 * time.Minute)}}
	if d, _ := b.cadence(now, false); d != 30*time.Minute {
		t.Errorf("under a tenth of Linear's budget the beat waits for the reset: %v", d)
	}
}

func TestAKeyPressWakesARestingHeartbeatAndIdleTicksAreStale(t *testing.T) {
	m := sampleModel(140, 44, ui.GlyphsSafe)
	m.beat = beat{input: sampleNow.Add(-20 * time.Minute), started: sampleNow.Add(-6 * time.Minute), done: sampleNow.Add(-6 * time.Minute), resting: true, gen: 4}
	if _, cmd := m.Update(tea.KeyPressMsg{Code: 'j'}); cmd == nil || m.beat.gen != 5 || !m.beat.input.Equal(sampleNow) {
		t.Fatalf("a key press after a rest asks for a beat: gen %d", m.beat.gen)
	}
	if m.noteInput() != nil {
		t.Error("a key press while the operator is active changes nothing")
	}
	if _, cmd := m.Update(beatTickEvent{gen: 4}); cmd != nil || m.beat.pending {
		t.Error("a tick of an older schedule is stale")
	}
	m.beat = beat{input: sampleNow.Add(-4 * time.Minute), started: sampleNow.Add(-11 * time.Second), done: sampleNow.Add(-10 * time.Second), gen: 1}
	if m.noteInput() == nil || m.beat.gen != 2 {
		t.Error("a click on a slow heartbeat brings the minute beat back")
	}
}

func TestAReceivedBeatRefreshesTheGhostsAndSchedulesTheNext(t *testing.T) {
	m := sampleModel(140, 44, ui.GlyphsSafe)
	s := snapWith(m.CWD, "acme/app")
	s.reviews["acme/app"] = s.keepCards(json.RawMessage(ghCardsJSON(t, ghReviews)), sampleNow)
	m.beat.input, m.beat.pending = sampleNow, true
	cmd := m.receiveBeat(beatEvent{gh: s, lin: (*linSnapshot)(nil).clone()})
	if len(m.reviews) != 2 || m.beat.pending || m.beat.seq != 1 || cmd == nil {
		t.Fatalf("reviews %d, pending %v, seq %d", len(m.reviews), m.beat.pending, m.beat.seq)
	}
	ghosts := 0
	for _, task := range m.data.Tasks {
		if task.Review != nil {
			ghosts++
		}
	}
	if ghosts != 2 {
		t.Errorf("ghosts = %d", ghosts)
	}
	m.beat.input = sampleNow.Add(-16 * time.Minute)
	m.beat.pending = true
	m.receiveBeat(beatEvent{gh: s, lin: (*linSnapshot)(nil).clone()})
	if !m.beat.resting {
		t.Error("after fifteen idle minutes the heartbeat rests")
	}
	m.data.Tasks = append(m.data.Tasks, Task{ID: "rv", Ticket: "https://github.com/acme/app/pull/9", Phase: "Review",
		State: schedule.Running, Live: true})
	m.beat.pending = true
	m.receiveBeat(beatEvent{gh: s, lin: (*linSnapshot)(nil).clone()})
	if m.beat.resting {
		t.Error("a live review keeps the minute beat")
	}
}

func TestLinearAsksOnceForEveryTicketAndThePickersList(t *testing.T) {
	post, token := linearPost, tokenFor
	t.Cleanup(func() { linearPost, tokenFor = post, token })
	tokenFor = func(_, name string) string { return "lin_" + name }
	var bodies []string
	linearPost = func(tok string, body []byte) ([]byte, http.Header, error) {
		if tok != "lin_LINEAR_API_KEY" {
			return nil, nil, errors.New("wrong token")
		}
		bodies = append(bodies, string(body))
		h := http.Header{}
		h.Set("X-RateLimit-Requests-Limit", "2500")
		h.Set("X-RateLimit-Requests-Remaining", "2400")
		h.Set("X-RateLimit-Complexity-Limit", "3000000")
		h.Set("X-RateLimit-Complexity-Remaining", "100000")
		h.Set("X-RateLimit-Complexity-Reset", "1796241600000")
		return []byte(`{"data":{"i0":{"identifier":"CONN-4","title":"Acumatica","url":"u"},"i1":null,
			"a0":{"assignedIssues":{"nodes":[
			{"identifier":"CONN-113","title":"Share discovery","url":"https://linear.app/x/CONN-113","updatedAt":"2026-11-27T10:00:00Z","state":{"name":"Backlog","type":"backlog"}},
			{"identifier":"CONN-4","title":"Acumatica re-fetches","url":"https://linear.app/x/CONN-4","updatedAt":"2026-11-20T10:00:00Z","state":{"name":"In Progress","type":"started"}},
			{"identifier":"CONN-28","title":"Projector PSA","url":"https://linear.app/x/CONN-28","updatedAt":"2026-11-25T10:00:00Z","state":{"name":"In Review","type":"started"}}]}}},
			"errors":[{"message":"Entity not found: Issue"}]}`), h, nil
	}
	d := emptyDemand()
	l := d.lin("LINEAR_API_KEY")
	l.ids = []string{"CONN-4", "CONN-404"}
	l.assigned["linear\x00Linear"] = []string{"completed", "canceled"}
	s := fetchLinear(nil, d, "/repo", sampleNow)
	if len(bodies) != 1 {
		t.Fatalf("asked %d times; one token is one request", len(bodies))
	}
	for _, want := range []string{`i0: issue(id: \"CONN-4\") { ...issue }`, `i1: issue(id: \"CONN-404\")`,
		`a0: viewer { assignedIssues(first: 100, orderBy: updatedAt, filter: { state: { type: { nin: [\"completed\",\"canceled\"] } } })`,
		"fragment issue on Issue"} {
		if !strings.Contains(bodies[0], want) {
			t.Errorf("the beat's Linear query lacks %s:\n%s", want, bodies[0])
		}
	}
	if s.issue("conn-4").Title != "Acumatica" || s.failed {
		t.Errorf("issue = %+v; a missing issue is no failure", s.issue("CONN-4"))
	}
	tasks, note, ok := s.assignedTo("LINEAR_API_KEY", "linear\x00Linear")
	var order []string
	for _, x := range tasks {
		order = append(order, x.fields["id"])
	}
	if !ok || note != "" || strings.Join(order, ",") != "CONN-28,CONN-4,CONN-113" {
		t.Errorf("assigned = %v %q; started first, newest first within", order, note)
	}
	if s.limit != 3000000 || s.remaining != 100000 || s.rateWait(sampleNow) == 0 {
		t.Errorf("the scarcer budget rules: %d of %d", s.remaining, s.limit)
	}
	tokenFor = func(string, string) string { return "" }
	if _, note, ok := fetchLinear(nil, d, "/repo", sampleNow).assignedTo("LINEAR_API_KEY", "linear\x00Linear"); !ok ||
		!strings.Contains(note, "set LINEAR_API_KEY in the workspace .env") {
		t.Errorf("no token: %q", note)
	}
}

func TestLinearAsksForFortyIssuesABeatTheLongestUnreadFirst(t *testing.T) {
	t.Parallel()
	s := (*linSnapshot)(nil).clone()
	var ids []string
	for i := range 45 {
		ids = append(ids, "CONN-"+string(rune('A'+i/26))+string(rune('A'+i%26)))
	}
	for _, id := range ids[:40] {
		s.seen["K\x00issue:"+id] = sampleNow
	}
	got := s.rotate("K", ids)
	if len(got) != linearIssuesPerBeat || got[0] != ids[40] || got[4] != ids[44] {
		t.Errorf("rotate = %v", got[:6])
	}
}

func TestADemandNoBeatAnsweredAsksForAnEarlyBeat(t *testing.T) {
	m := sampleModel(140, 44, ui.GlyphsSafe)
	m.beat.input, m.beat.started = sampleNow, sampleNow.Add(-time.Minute)
	m.data.Tasks = []Task{{ID: "a", Branch: "feature", Ticket: "CONN-1", State: schedule.Running}}
	d := m.demand()
	if !d.coldIn(nil, nil) || len(d.heads[m.CWD]) != 1 || d.linear["LINEAR_API_KEY"].ids[0] != "CONN-1" {
		t.Fatalf("demand = %+v", d)
	}
	if m.coldBeat() == nil {
		t.Error("a task no beat answered asks for an early beat")
	}
	m.beat.pending = true
	if m.coldBeat() != nil {
		t.Error("never while a beat is in flight")
	}
}

func TestTheRepositoryIsTheRemoteGhWouldUse(t *testing.T) {
	t.Parallel()
	for config, want := range map[string]string{
		"remote.origin.url git@github.com:me/app.git\nremote.upstream.url https://github.com/acme/app.git":                       "acme/app",
		"remote.origin.url ssh://git@github.com/me/app.git":                                                                      "me/app",
		"remote.fork.url https://github.com/me/app\nremote.origin.url https://github.com/acme/app\nremote.fork.gh-resolved base": "me/app",
		"remote.origin.url /tmp/origin\nremote.origin.gh-resolved acme/app":                                                      "acme/app",
		"remote.origin.url https://gitlab.com/acme/app.git":                                                                      "",
	} {
		if got := slugFromRemotes(config); got != want {
			t.Errorf("%q → %q, want %q", config, got, want)
		}
	}
}

func TestAStackSaysChangesRequestedIfAnyPRAndApprovedOnlyIfEvery(t *testing.T) {
	m := sampleModel(140, 44, ui.GlyphsSafe)
	approved := func(who ...string) prVerdict { return prVerdict{"APPROVED", prReviews{Approved: who}} }
	chip := func(vs ...prVerdict) string { return ansi.Strip(m.verdictChip(vs...)) }
	if got := chip(approved("ana", "kai"), approved("kai"), approved("kai", "lee")); got != " ✓ Approved by @kai " {
		t.Errorf("every PR approved names who approved them all: %q", got)
	}
	if got := chip(approved("ana"), approved("kai")); got != " ✓ Approved by @ana +1 " {
		t.Errorf("no common approver names every approver: %q", got)
	}
	if got := chip(approved("ana"), prVerdict{"REVIEW_REQUIRED", prReviews{}}); got != "" {
		t.Errorf("one PR still waiting is no approval: %q", got)
	}
	changes := prVerdict{"CHANGES_REQUESTED", prReviews{ChangesRequested: []string{"lee"}}}
	if got := chip(approved("ana"), changes, prVerdict{"", prReviews{ChangesRequested: []string{"dana", "lee"}}}); got != " Changes requested by @lee +1 " {
		t.Errorf("changes requested on any PR wins: %q", got)
	}
	m.glyphs = ui.GlyphsASCII
	if got := chip(approved("kai")); got != "[Approved by @kai]" {
		t.Errorf("ascii = %q", got)
	}
}

func TestAnApprovalOutlivesALaterComment(t *testing.T) {
	t.Parallel()
	item := func(who, state string) reviewItem {
		var it reviewItem
		it.Author.Login, it.State = who, state
		return it
	}
	rv := verdictsOf([]reviewItem{item("kai", "COMMENTED"), item("dana", "COMMENTED")},
		[]reviewItem{item("kai", "APPROVED"), item("lee", "CHANGES_REQUESTED"), item("old", "DISMISSED")})
	if strings.Join(rv.Approved, ",") != "kai" || strings.Join(rv.ChangesRequested, ",") != "lee" || strings.Join(rv.Commented, ",") != "dana" {
		t.Errorf("reviews = %+v", rv)
	}
}

func TestReviewRunsStacksAndOwnPRCardsCarryTheVerdictChip(t *testing.T) {
	m := sampleModel(150, 48, ui.GlyphsSafe)
	run := Task{ID: "rv", Title: "Review #12: Snowflake incremental", Ticket: "https://github.com/acme/app/pull/12", Phase: "Review",
		State: schedule.Running, Live: true, Agent: "claudecode"}
	own := Task{ID: "own", Title: "Meter usage", Branch: "meter", State: schedule.Attention, Agent: "codex"}
	m.data.Tasks = []Task{run, own}
	m.beat.gh = snapWith(m.CWD, "acme/app")
	m.beat.gh.pulls[run.Ticket] = ghPull{ReviewRequest: ReviewRequest{Number: 12, URL: run.Ticket, Decision: "APPROVED",
		Reviews: prReviews{Approved: []string{"ana"}}}}
	m.metadata[metadataKey(own)] = taskMetadata{id: own.ID, key: metadataKey(own), prs: []prInfo{
		{Number: 7, URL: "https://github.com/acme/app/pull/7", State: "OPEN", Review: "CHANGES_REQUESTED", Reviews: prReviews{ChangesRequested: []string{"lee"}}},
		{Number: 6, URL: "https://github.com/acme/app/pull/6", State: "CLOSED", Review: "APPROVED"}}}
	if top := ansi.Strip(m.taskCard(0, run, 60)[0]); !strings.Contains(top, "Approved by @ana") {
		t.Errorf("a review run's card: %q", top)
	}
	if top := ansi.Strip(m.taskCard(1, own, 60)[0]); !strings.Contains(top, "Changes requested by @lee") {
		t.Errorf("an own PR's card: %q", top)
	}
	if top := ansi.Strip(m.taskCard(1, own, 30)[0]); strings.Contains(top, "Changes") {
		t.Errorf("a card too narrow for the chip drops it: %q", top)
	}
	stack := []stackPR{{ReviewRequest: ReviewRequest{Number: 1, Decision: "APPROVED", Reviews: prReviews{Approved: []string{"kai"}}}},
		{ReviewRequest: ReviewRequest{Number: 2, Decision: "APPROVED", Reviews: prReviews{Approved: []string{"kai", "ana"}}}}}
	if top := ansi.Strip(m.deckCard(own, stack, 1, false, 60)[0]); !strings.Contains(top, "2/2") || !strings.Contains(top, "Approved by @kai +1") {
		t.Errorf("a deck card names its own PR's approvers beside k/n: %q", top)
	}
	m.metadata[metadataKey(own)] = taskMetadata{id: own.ID, key: metadataKey(own), stack: stack}
	if top := ansi.Strip(m.taskCard(1, own, 60)[0]); !strings.Contains(top, "Approved by @kai ") {
		t.Errorf("a stacked card speaks for every PR: %q", top)
	}
}

func TestAPRIsFoundByAnyFormOfItsAddress(t *testing.T) {
	t.Parallel()
	s := snapWith("/repo", "acme/app")
	s.store(ghCard{Number: 12, URL: "https://github.com/Acme/App/pull/12", BaseRefName: "dev"}, sampleNow, false)
	for _, url := range []string{"https://github.com/acme/app/pull/12", "https://github.com/Acme/App/pull/12/files"} {
		if p, ok := s.pull(url); !ok || p.Base != "dev" {
			t.Errorf("%s → %+v %v", url, p, ok)
		}
	}
}
