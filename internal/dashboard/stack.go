// SPEC: _spec/internal/dashboard/pr-stacks.puml
package dashboard

import (
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// stackPR is one pull request of a stack, with the review threads on it.
type stackPR struct {
	ReviewRequest
	threads []comment
}

// openPRs caches each repository's open pull requests for a minute; every stacked task in it reads the same list.
var (
	openPRsMu sync.Mutex
	openPRs   = map[string]openPRList{}
)

type openPRList struct {
	prs []ReviewRequest
	at  time.Time
}

// readOpenPRs lists the open pull requests of dir's repository, through gh.
func readOpenPRs(dir string) ([]ReviewRequest, error) {
	openPRsMu.Lock()
	cached, ok := openPRs[dir]
	openPRsMu.Unlock()
	if ok && time.Since(cached.at) < time.Minute {
		return cached.prs, nil
	}
	out, err := reviewCommand(dir, "pr", "list", "--state", "open", "--limit", "200", "--json", prListFields)
	if err != nil {
		return nil, err
	}
	prs, err := decodePRList(out)
	if err != nil {
		return nil, err
	}
	openPRsMu.Lock()
	openPRs[dir] = openPRList{prs, time.Now()}
	openPRsMu.Unlock()
	return prs, nil
}

// stackOf is the chain of open pull requests that number sits in, base first: down through each base that is
// another PR's head, up through the lowest-numbered PR based on each head, never onto a PR whose head is one of
// the long-lived bases. One PR alone is no stack.
func stackOf(prs []ReviewRequest, number int, bases []string) []ReviewRequest {
	at := slices.IndexFunc(prs, func(r ReviewRequest) bool { return r.Number == number })
	if at < 0 {
		return nil
	}
	byHead := map[string]ReviewRequest{}
	for _, r := range prs {
		byHead[r.Head] = r
	}
	chain := []ReviewRequest{prs[at]}
	seen := map[int]bool{number: true}
	for below, ok := byHead[chain[0].Base]; ok && !seen[below.Number] && !isBase(below.Head, bases); below, ok = byHead[chain[0].Base] {
		seen[below.Number] = true
		chain = append([]ReviewRequest{below}, chain...)
	}
	for {
		top := chain[len(chain)-1]
		next := -1
		for i, r := range prs {
			if r.Base == top.Head && !seen[r.Number] && !isBase(r.Head, bases) && (next < 0 || r.Number < prs[next].Number) {
				next = i
			}
		}
		if next < 0 {
			break
		}
		seen[prs[next].Number] = true
		chain = append(chain, prs[next])
	}
	if len(chain) < 2 {
		return nil
	}
	return chain
}

// readStack is the stack the pull request number sits in, each PR with its review threads; nil when it stands alone.
func readStack(dir string, number int, bases []string) []stackPR {
	if ghPath() != nil || number <= 0 {
		return nil
	}
	prs, err := readOpenPRs(dir)
	if err != nil {
		return nil
	}
	chain := stackOf(prs, number, bases)
	if chain == nil {
		return nil
	}
	threads := stackThreads(dir, chain)
	out := make([]stackPR, len(chain))
	for i, r := range chain {
		out[i] = stackPR{ReviewRequest: r, threads: threads[r.Number]}
	}
	return out
}

// stackThreads reads every PR's review threads in one GraphQL call, an alias per PR.
func stackThreads(dir string, chain []ReviewRequest) map[int][]comment {
	owner, name, _, ok := prParts(chain[0].URL)
	if !ok {
		return nil
	}
	var q strings.Builder
	q.WriteString("query($owner: String!, $name: String!) { repository(owner: $owner, name: $name) {")
	for _, r := range chain {
		fmt.Fprintf(&q, " pr%d: pullRequest(number: %d) { %s }", r.Number, r.Number, threadFields)
	}
	q.WriteString(" } }")
	out, err := ghCommand(dir, "gh", "api", "graphql", "-f", "query="+q.String(), "-f", "owner="+owner, "-f", "name="+name)
	if err != nil {
		return nil
	}
	var v struct {
		Data struct {
			Repository map[string]json.RawMessage
		}
	}
	if json.Unmarshal(out, &v) != nil {
		return nil
	}
	got := map[int][]comment{}
	for alias, raw := range v.Data.Repository {
		n, err := strconv.Atoi(strings.TrimPrefix(alias, "pr"))
		if err != nil {
			continue
		}
		got[n] = parseThreads([]byte(`{"data":{"repository":{"pullRequest":` + string(raw) + `}}}`))
	}
	return got
}

// stackView is the k-th pull request of parent's stack as a task of its own: a PR view the files, the diff, the
// comment card and a review act on. stackBase names the PR below, whose head the diff starts from.
func stackView(parent Task, stack []stackPR, k int) Task {
	r := stack[k].ReviewRequest
	c := Task{ID: parent.ID + "#" + strconv.Itoa(r.Number), Title: r.Title, Agent: parent.Agent, Ticket: r.URL,
		Review: &r, State: reviewState, Phase: fmt.Sprintf("%d/%d", k+1, len(stack)), Report: parent.Report,
		stackParent: parent.ID}
	if k > 0 {
		c.stackBase = stack[k-1].Number
	}
	c.Notes.reviewer = parent.Notes.reviewer
	for _, cm := range parent.Notes.comments {
		if slices.ContainsFunc(r.Files, func(f string) bool { return f == cm.path || strings.HasSuffix(f, "/"+cm.path) }) {
			c.Notes.comments = append(c.Notes.comments, cm)
		}
	}
	return c
}

// stackConfig is dashboard.yml's stacks block.
type stackConfig struct {
	Bases []string `yaml:"bases"` // branch patterns (path.Match) a stack never walks onto: its long-lived bases
}

// defaultStackBases are the long-lived branches a stack builds on rather than holds.
var defaultStackBases = []string{"main", "master", "develop", "release/*", "release-*"}

// stackBases are the base patterns dashboard.yml sets, else the defaults.
func (m *dashModel) stackBases() []string {
	if s := m.config().Stacks; s != nil && len(s.Bases) > 0 {
		return s.Bases
	}
	return defaultStackBases
}

// isBase says whether a PR's head is a long-lived base: a stack stops before it.
func isBase(head string, bases []string) bool {
	for _, p := range bases {
		if ok, err := path.Match(p, head); err == nil && ok {
			return true
		}
	}
	return false
}
