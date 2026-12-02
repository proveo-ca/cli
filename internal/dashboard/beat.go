// SPEC: _spec/internal/dashboard/provider-heartbeat.puml
package dashboard

import (
	"slices"
	"strings"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
)

// Heartbeat cadence: one beat a minute, every 5 minutes after 3 idle minutes, none after 15; a live review run
// keeps the minute beat.
const (
	beatEvery     = time.Minute
	beatSlow      = 5 * time.Minute
	beatSlowAfter = 3 * time.Minute
	beatStopAfter = 15 * time.Minute
	beatGap       = 2 * time.Second
)

// beat is the provider heartbeat: one GitHub query and one Linear query per tick feed every card.
type beat struct {
	gen     int       // the scheduled tick; a tick of another generation is stale
	seq     int       // beats landed; metadata derived from an older beat is stale
	pending bool      // a beat is in flight
	again   bool      // a beat was asked for while one ran
	resting bool      // no tick is scheduled: the operator is idle
	started time.Time // when the last beat left
	done    time.Time // when the last beat landed
	input   time.Time // the operator's last key press, click or scroll
	fails   int       // beats in a row a provider failed
	gh      *ghSnapshot
	lin     *linSnapshot
}

type (
	beatTickEvent struct{ gen int }
	beatEvent     struct {
		gh  *ghSnapshot
		lin *linSnapshot
	}
)

// cadence is the wait before the next beat; false while the heartbeat rests.
func (b *beat) cadence(now time.Time, liveReview bool) (time.Duration, bool) {
	d := beatEvery
	switch idle := now.Sub(b.input); {
	case liveReview:
	case idle >= beatStopAfter:
		return 0, false
	case idle >= beatSlowAfter:
		d = beatSlow
	}
	for i := 0; i < b.fails && d < beatSlow; i++ {
		d = min(2*d, beatSlow)
	}
	d = max(d, b.gh.rateWait(now), b.lin.rateWait(now))
	return d, true
}

// liveReview says whether an agentic review runs now.
func (m *dashModel) liveReview() bool {
	return slices.ContainsFunc(m.data.Tasks, func(t Task) bool {
		_, isReview := reviewPR(t)
		return isReview && t.Review == nil && t.Live
	})
}

// startBeat sends a beat now, unless one is in flight.
func (m *dashModel) startBeat() tea.Cmd {
	if m.beat.pending {
		m.beat.again = true
		return nil
	}
	m.beat.pending, m.beat.started, m.beat.resting = true, m.now(), false
	d, cwd, gh, lin, now := m.demand(), m.CWD, m.beat.gh, m.beat.lin, m.now()
	return func() tea.Msg {
		var wg sync.WaitGroup
		var e beatEvent
		wg.Go(func() { e.gh = fetchGitHub(gh, d, now) })
		wg.Go(func() { e.lin = fetchLinear(lin, d, cwd, now) })
		wg.Wait()
		return e
	}
}

// wantBeat asks for a beat soon: at once, or beatGap after the last one left.
func (m *dashModel) wantBeat() tea.Cmd {
	if m.beat.pending {
		m.beat.again = true
		return nil
	}
	m.beat.gen++
	gen := m.beat.gen
	wait := max(time.Millisecond, m.beat.started.Add(beatGap).Sub(m.now()))
	return tea.Tick(wait, func(time.Time) tea.Msg { return beatTickEvent{gen} })
}

// scheduleBeat sets the next tick from the cadence; none while the heartbeat rests.
func (m *dashModel) scheduleBeat() tea.Cmd {
	m.beat.gen++
	if m.beat.again {
		m.beat.again = false
		return m.wantBeat()
	}
	d, ok := m.beat.cadence(m.now(), m.liveReview())
	m.beat.resting = !ok
	if !ok {
		return nil
	}
	gen := m.beat.gen
	wait := max(time.Millisecond, m.beat.done.Add(d).Sub(m.now()))
	return tea.Tick(wait, func(time.Time) tea.Msg { return beatTickEvent{gen} })
}

// receiveBeat takes a landed beat: review requests, ghosts, the open picker, then the cards' metadata.
func (m *dashModel) receiveBeat(e beatEvent) tea.Cmd {
	m.beat.pending, m.beat.done = false, m.now()
	if e.gh.failed || e.lin.failed {
		m.beat.fails++
	} else {
		m.beat.fails = 0
	}
	m.beat.gh, m.beat.lin = e.gh, e.lin
	m.beat.seq++
	if reviews, ok := m.beat.gh.reviewRequests(m.CWD); ok {
		m.reviews = reviews
	}
	m.regroup()
	m.fillPicker()
	return tea.Batch(m.nextMetadata(), m.scheduleBeat(), m.coldBeat())
}

// noteInput records a key press, click or scroll; one that wakes a slow or resting heartbeat beats when due.
func (m *dashModel) noteInput() tea.Cmd {
	now := m.now()
	slow := now.Sub(m.beat.input) >= beatSlowAfter
	m.beat.input = now
	if !slow || m.beat.pending || m.beat.started.IsZero() {
		return nil
	}
	if m.beat.resting || now.Sub(m.beat.done) >= beatEvery {
		return m.wantBeat()
	}
	m.beat.gen++
	gen := m.beat.gen
	return tea.Tick(max(time.Millisecond, m.beat.done.Add(beatEvery).Sub(now)), func(time.Time) tea.Msg { return beatTickEvent{gen} })
}

// coldBeat asks for an early beat when a card wants something no beat has answered yet.
func (m *dashModel) coldBeat() tea.Cmd {
	if m.beat.started.IsZero() || m.beat.pending || m.beat.resting || m.beat.fails > 0 || !m.demand().coldIn(m.beat.gh, m.beat.lin) {
		return nil
	}
	return m.wantBeat()
}

// demand is what every card, deck and open picker wants from the providers this beat.
type demand struct {
	reviewDirs []string            // checkouts whose review requests are wanted
	heads      map[string][]string // checkout → branches whose PRs are wanted
	pulls      map[string]bool     // PR URL → wanted, true with its review threads
	issues     []string            // GitHub issue URLs whose body is wanted
	searches   map[string]ghSearch // picker source key → its pull request search
	linear     map[string]*linDemand
}

// ghSearch is a picker source's search in a checkout's repository.
type ghSearch struct{ dir, query string }

// linDemand is what one Linear token is asked for.
type linDemand struct {
	ids      []string            // issue identifiers
	assigned map[string][]string // picker source key → the state types it hides
}

func (d *demand) head(dir, branch string) {
	if branch == "" || branch == "HEAD" || slices.Contains(d.heads[dir], branch) {
		return
	}
	d.heads[dir] = append(d.heads[dir], branch)
}

func (d *demand) pull(url string, threads bool) {
	if _, _, _, ok := prParts(url); ok {
		d.pulls[url] = d.pulls[url] || threads
	}
}

func (d *demand) lin(tokenVar string) *linDemand {
	l := d.linear[tokenVar]
	if l == nil {
		l = &linDemand{assigned: map[string][]string{}}
		d.linear[tokenVar] = l
	}
	return l
}

// demand gathers every task's branches, PRs, issues and tickets, and the open picker's sources.
func (m *dashModel) demand() demand {
	d := demand{reviewDirs: []string{m.CWD}, heads: map[string][]string{}, pulls: map[string]bool{},
		searches: map[string]ghSearch{}, linear: map[string]*linDemand{}}
	for _, raw := range m.data.Tasks {
		if raw.Review != nil || raw.ID == "" {
			continue
		}
		t := m.withGuestWork(raw)
		meta := m.metadata[metadataKey(t)]
		dir := firstNonEmpty(t.Repo, m.CWD)
		if t.Git != "GitLab" {
			for _, h := range taskHeads(t, meta.heads) {
				d.head(dir, h)
			}
		}
		if strings.Contains(t.Ticket, "/pull/") {
			d.pull(t.Ticket, true)
		}
		d.pull(meta.pr.URL, true)
		for _, p := range meta.prs {
			d.pull(p.URL, false)
		}
		for _, s := range meta.stack {
			d.pull(s.URL, true)
		}
		if ghIssueURL(t.Ticket) {
			d.issues = append(d.issues, t.Ticket)
		}
		id := linearIdentifier(t)
		if id == "" && len(meta.pr.Tickets) > 0 {
			id = meta.pr.Tickets[0]
		}
		if l := d.lin(linearKey); id != "" && !slices.Contains(l.ids, id) {
			l.ids = append(l.ids, id)
		}
	}
	if _, open := topOf[*pickerOverlay](m); open {
		for _, s := range m.pickSources {
			switch s.Kind {
			case "github":
				d.searches[s.Kind+"\x00"+s.Name] = ghSearch{dir: m.CWD, query: s.Search}
			case "linear":
				d.lin(s.TokenVar).assigned[s.Kind+"\x00"+s.Name] = s.HideStates
			}
		}
	}
	return d
}

// taskHeads are the branches a task works on: its sandbox's checkouts, else the ones its last read found, then its own.
func taskHeads(t Task, found []string) []string {
	heads := slices.Clone(t.Branches)
	if len(heads) == 0 {
		heads = slices.Clone(found)
	}
	if t.Branch != "" && !slices.Contains(heads, t.Branch) {
		heads = append(heads, t.Branch)
	}
	return heads
}

// coldIn says whether a beat has yet to answer part of the demand.
func (d demand) coldIn(gh *ghSnapshot, lin *linSnapshot) bool {
	for dir, heads := range d.heads {
		for _, h := range heads {
			if !gh.answered(headKey(dir, h)) {
				return true
			}
		}
	}
	for url, threads := range d.pulls {
		if !gh.answered("pull:"+url) || (threads && !gh.answered("threads:"+url)) {
			return true
		}
	}
	for key := range d.searches {
		if !gh.answered("search:" + key) {
			return true
		}
	}
	for tokenVar, l := range d.linear {
		for _, id := range l.ids {
			if !lin.answered(tokenVar, "issue:"+strings.ToUpper(id)) {
				return true
			}
		}
		for key := range l.assigned {
			if !lin.answered(tokenVar, "assigned:"+key) {
				return true
			}
		}
	}
	return false
}

func headKey(dir, branch string) string { return "head:" + dir + "\x00" + branch }
