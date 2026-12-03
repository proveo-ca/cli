// SPEC: _spec/internal/dashboard/provider-heartbeat.puml
package dashboard

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ghSnapshot is GitHub as the beats answered it; a beat copies it and never changes it after.
type ghSnapshot struct {
	slugs     map[string]string          // checkout → owner/name; "" when it is not on GitHub
	pulls     map[string]ghPull          // PR URL → the PR
	heads     map[string][]string        // headKey → the branch's PR URLs, newest first
	open      map[string][]ReviewRequest // owner/name → its open PRs: number, URL, title, head, base, draft
	reviews   map[string][]string        // owner/name → the PRs asking the gh user for a review
	issues    map[string]string          // issue URL → its body
	searches  map[string][]string        // picker source key → the PRs its search found
	seen      map[string]time.Time       // demand key → when a beat answered it
	note      string                     // why GitHub could not answer, e.g. gh is missing
	failed    bool                       // the beat's request failed
	limit     int                        // the GraphQL points an hour
	remaining int
	reset     time.Time
}

// ghPull is one pull request as the card fragment reads it.
type ghPull struct {
	ReviewRequest
	State      string // OPEN, MERGED or CLOSED
	Cross      bool   // its head lives in a fork
	Updated    time.Time
	threads    []comment
	hasThreads bool
}

func (s *ghSnapshot) clone() *ghSnapshot {
	if s == nil {
		return &ghSnapshot{slugs: map[string]string{}, pulls: map[string]ghPull{}, heads: map[string][]string{},
			open: map[string][]ReviewRequest{}, reviews: map[string][]string{}, issues: map[string]string{},
			searches: map[string][]string{}, seen: map[string]time.Time{}}
	}
	c := *s
	c.slugs, c.pulls, c.heads, c.open = maps.Clone(s.slugs), maps.Clone(s.pulls), maps.Clone(s.heads), maps.Clone(s.open)
	c.reviews, c.issues, c.searches, c.seen = maps.Clone(s.reviews), maps.Clone(s.issues), maps.Clone(s.searches), maps.Clone(s.seen)
	c.note, c.failed = "", false
	return &c
}

// answered says whether a beat answered key, or GitHub cannot be asked at all.
func (s *ghSnapshot) answered(key string) bool {
	if s == nil {
		return false
	}
	_, ok := s.seen[key]
	return ok || s.note != ""
}

// rateWait is how long to hold off when under a tenth of the hour's points remain: until they reset, an hour at most.
func (s *ghSnapshot) rateWait(now time.Time) time.Duration {
	if s == nil || s.limit == 0 || s.remaining*10 >= s.limit || !s.reset.After(now) {
		return 0
	}
	return min(s.reset.Sub(now), time.Hour)
}

func (s *ghSnapshot) pull(url string) (ghPull, bool) {
	if s == nil {
		return ghPull{}, false
	}
	p, ok := s.pulls[prKey(url)]
	return p, ok
}

// reviewRequests are the open PRs asking the gh user for a review in dir's repository, newest first.
func (s *ghSnapshot) reviewRequests(dir string) ([]ReviewRequest, bool) {
	if s == nil {
		return nil, false
	}
	slug := s.slugs[dir]
	urls, ok := s.reviews[slug]
	if !ok {
		return nil, false
	}
	var out []ReviewRequest
	for _, u := range urls {
		if p, ok := s.pull(u); ok {
			out = append(out, p.ReviewRequest)
		}
	}
	slices.SortStableFunc(out, func(a, b ReviewRequest) int { return b.Created.Compare(a.Created) })
	return out, true
}

// prsFor is the PR of each head branch in dir's repository, in heads' order, its own repository's and open first;
// note says why there are none.
func (s *ghSnapshot) prsFor(dir string, heads []string) ([]prInfo, string) {
	if s == nil {
		return nil, ""
	}
	var found []prInfo
	for _, head := range heads {
		if head == "" || head == "HEAD" {
			continue
		}
		var prs []ghPull
		for _, u := range s.heads[headKey(dir, head)] {
			if p, ok := s.pull(u); ok && !p.Cross && p.Head == head {
				prs = append(prs, p)
			}
		}
		slices.SortStableFunc(prs, func(a, b ghPull) int { return boolRank(b.State == "OPEN") - boolRank(a.State == "OPEN") })
		if len(prs) == 0 || slices.ContainsFunc(found, func(f prInfo) bool { return f.Number == prs[0].Number }) {
			continue
		}
		found = append(found, prs[0].info(head))
	}
	if len(found) == 0 {
		return nil, s.note
	}
	return found, ""
}

// threadsOf are the review threads of the PR at url.
func (s *ghSnapshot) threadsOf(url string) []comment {
	p, _ := s.pull(url)
	return p.threads
}

// stackFor is the stack the PR at url sits in, base first, each PR with its threads; nil when it stands alone.
func (s *ghSnapshot) stackFor(url string, bases []string) []stackPR {
	_, _, n, ok := prParts(url)
	if s == nil || !ok {
		return nil
	}
	chain := stackOf(s.open[repoOfURL(url)], n, bases)
	if chain == nil {
		return nil
	}
	out := make([]stackPR, len(chain))
	for i, r := range chain {
		out[i] = stackPR{ReviewRequest: r}
		if p, ok := s.pull(r.URL); ok {
			out[i] = stackPR{ReviewRequest: p.ReviewRequest, threads: p.threads}
		}
	}
	return out
}

func (s *ghSnapshot) issueBody(url string) string {
	if s == nil {
		return ""
	}
	return s.issues[url]
}

// search is what a picker source's search found; false until a beat answers it.
func (s *ghSnapshot) search(key string) ([]ghPull, string, bool) {
	if s == nil {
		return nil, "", false
	}
	urls, ok := s.searches[key]
	if !ok {
		return nil, s.note, s.note != ""
	}
	var out []ghPull
	for _, u := range urls {
		if p, ok := s.pull(u); ok {
			out = append(out, p)
		}
	}
	return out, "", true
}

func (p ghPull) info(head string) prInfo {
	return prInfo{Number: p.Number, URL: p.URL, State: p.State, Draft: p.Draft, Review: p.Decision, Reviews: p.Reviews,
		Head: head, Base: p.Base, Title: p.Title, Tickets: linearRefs(p.Title, p.Head, p.Body), Plan: planRef(p.Body, p.Files),
		Created: p.Created, Links: prLinks(p.Body, p.URL)}
}

// ghGraphQL posts one GraphQL request body through gh.
var ghGraphQL = func(body []byte) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "gh", "api", "graphql", "--input", "-")
	cmd.Stdin = bytes.NewReader(body)
	cmd.Env = append(os.Environ(), "GH_PROMPT_DISABLED=1")
	cmd.WaitDelay = time.Second
	return cmd.Output()
}

// fetchGitHub asks GitHub for the whole demand in one GraphQL request and folds the answer into a copy of prev.
func fetchGitHub(prev *ghSnapshot, d demand, now time.Time) *ghSnapshot {
	s := prev.clone()
	if ghPath() != nil {
		s.note = "install gh for PR status"
		return s
	}
	q := ghQuery{repos: map[string]*ghRepoAsk{}}
	for _, dir := range d.reviewDirs {
		if slug := s.slug(dir); slug != "" {
			q.top(fmt.Sprintf(`search(type: ISSUE, first: 30, query: %s) { nodes { ... on PullRequest { ...card } } }`,
				gqlString("is:pr is:open "+reviewSearch+" repo:"+slug)), "", func(raw json.RawMessage, s *ghSnapshot) {
				s.reviews[slug] = s.keepCards(raw, now)
			})
		}
	}
	for key, search := range d.searches {
		slug := s.slug(search.dir)
		if slug == "" {
			s.searches[key], s.seen["search:"+key] = nil, now
			continue
		}
		q.top(fmt.Sprintf(`search(type: ISSUE, first: 50, query: %s) { nodes { ... on PullRequest { ...card } } }`,
			gqlString(strings.TrimSpace("is:pr is:open repo:"+slug+" "+search.query))), "search:"+key, func(raw json.RawMessage, s *ghSnapshot) {
			s.searches[key] = s.keepCards(raw, now)
		})
	}
	for dir, heads := range d.heads {
		slug := s.slug(dir)
		for _, head := range heads {
			key := headKey(dir, head)
			if slug == "" {
				s.seen[key] = now
				continue
			}
			q.repo(slug).ask(fmt.Sprintf(`pullRequests(headRefName: %s, first: 10, orderBy: {field: CREATED_AT, direction: DESC}) { nodes { ...card } }`,
				gqlString(head)), key, func(raw json.RawMessage, s *ghSnapshot) {
				s.heads[key] = s.keepCards(raw, now)
			})
		}
	}
	for url, threads := range d.pulls {
		_, _, n, _ := prParts(url)
		slug, fields := repoOfURL(url), "...card"
		if threads {
			fields += " ...threads"
			q.openList(slug, now)
		}
		q.repo(slug).ask(fmt.Sprintf(`pullRequest(number: %d) { %s }`, n, fields), "pull:"+url, func(raw json.RawMessage, s *ghSnapshot) {
			if !s.keepCard(raw, now, threads) {
				delete(s.pulls, prKey(url))
			}
			if threads {
				s.seen["threads:"+url] = now
			}
		})
	}
	for _, url := range d.issues {
		parts := strings.Split(strings.TrimPrefix(url, "https://github.com/"), "/")
		n, err := strconv.Atoi(parts[3])
		if err != nil {
			continue
		}
		q.repo(parts[0]+"/"+parts[1]).ask(fmt.Sprintf(`issue(number: %d) { body }`, n), "issue:"+url, func(raw json.RawMessage, s *ghSnapshot) {
			var v struct{ Body string }
			_ = json.Unmarshal(raw, &v)
			s.issues[url] = v.Body
		})
	}
	if q.empty() {
		return s
	}
	out, err := ghGraphQL(q.body())
	var v struct {
		Data   map[string]json.RawMessage
		Errors []struct{ Message string }
	}
	if json.Unmarshal(out, &v) != nil || v.Data == nil {
		s.failed, s.note = true, ghNote(err, v.Errors)
		return s
	}
	q.apply(v.Data, s, now)
	var rate struct {
		Limit, Remaining int
		ResetAt          time.Time
	}
	if json.Unmarshal(v.Data["rateLimit"], &rate) == nil {
		s.limit, s.remaining, s.reset = rate.Limit, rate.Remaining, rate.ResetAt
	}
	s.prune(now)
	return s
}

// ghNote says why GitHub did not answer: a sign-in it needs, else gh's last words.
func ghNote(err error, errs []struct{ Message string }) string {
	why := ""
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit):
		why = lastLine(string(exit.Stderr))
	case err != nil:
		why = err.Error()
	case len(errs) > 0:
		why = errs[0].Message
	}
	if strings.Contains(why, "auth login") || strings.Contains(why, "HTTP 401") {
		return "gh auth login for PR status"
	}
	return safeText("gh: " + firstNonEmpty(why, "no answer"))
}

// keepCards stores the cards of a connection or search and returns their URLs.
func (s *ghSnapshot) keepCards(raw json.RawMessage, now time.Time) []string {
	var v struct{ Nodes []json.RawMessage }
	_ = json.Unmarshal(raw, &v)
	var urls []string
	for _, n := range v.Nodes {
		var c ghCard
		if json.Unmarshal(n, &c) != nil || c.URL == "" {
			continue
		}
		s.store(c, now, false)
		urls = append(urls, c.URL)
	}
	return urls
}

// keepCard stores one PR; false when GitHub has no such PR.
func (s *ghSnapshot) keepCard(raw json.RawMessage, now time.Time, threads bool) bool {
	var c ghCard
	if json.Unmarshal(raw, &c) != nil || c.URL == "" {
		return false
	}
	s.store(c, now, threads)
	return true
}

// store keeps c, and the threads an earlier beat read when this one did not ask for them.
func (s *ghSnapshot) store(c ghCard, now time.Time, threads bool) {
	p := c.pull()
	if threads {
		p.threads, p.hasThreads = c.ReviewThreads.comments(), true
	} else if old, ok := s.pull(c.URL); ok && old.hasThreads {
		p.threads, p.hasThreads = old.threads, true
	}
	s.pulls[prKey(c.URL)], s.seen["pull:"+c.URL] = p, now
}

// prune forgets what no beat asked for in an hour.
func (s *ghSnapshot) prune(now time.Time) {
	for key, at := range s.seen {
		if now.Sub(at) < time.Hour {
			continue
		}
		delete(s.seen, key)
		kind, rest, _ := strings.Cut(key, ":")
		switch kind {
		case "pull":
			delete(s.pulls, prKey(rest))
		case "head":
			delete(s.heads, key)
		case "issue":
			delete(s.issues, rest)
		case "search":
			delete(s.searches, rest)
		case "open":
			delete(s.open, rest)
		}
	}
}

// slug is dir's GitHub repository, read once per checkout.
func (s *ghSnapshot) slug(dir string) string {
	if slug, ok := s.slugs[dir]; ok {
		return slug
	}
	slug := repoSlug(dir)
	s.slugs[dir] = slug
	return slug
}

var repoSlugs sync.Map

// repoSlug is the owner/name gh would use in dir: the remote gh resolved, else upstream, github, origin, any.
var repoSlug = func(dir string) string {
	if v, ok := repoSlugs.Load(dir); ok {
		return v.(string)
	}
	out, _ := git(dir, "config", "--get-regexp", `^remote\..*\.(url|gh-resolved)$`)
	slug := slugFromRemotes(out)
	repoSlugs.Store(dir, slug)
	return slug
}

func slugFromRemotes(config string) string {
	urls, order := map[string]string{}, []string{}
	resolved := ""
	for _, line := range strings.Split(config, "\n") {
		key, value, _ := strings.Cut(strings.TrimSpace(line), " ")
		key = strings.TrimPrefix(key, "remote.")
		dot := strings.LastIndex(key, ".")
		if dot < 0 {
			continue
		}
		name, field := key[:dot], key[dot+1:]
		switch field {
		case "url":
			urls[name] = value
			order = append(order, name)
		case "gh-resolved":
			if strings.Contains(value, "/") {
				return value
			}
			resolved = name
		}
	}
	for _, name := range append([]string{resolved, "upstream", "github", "origin"}, order...) {
		if slug := githubSlug(urls[name]); slug != "" {
			return slug
		}
	}
	return ""
}

// githubSlug reads owner/name from a github.com remote URL: https, ssh or scp-like.
func githubSlug(remote string) string {
	for _, prefix := range []string{"https://github.com/", "http://github.com/", "ssh://git@github.com/", "git@github.com:", "git://github.com/"} {
		if rest, ok := strings.CutPrefix(remote, prefix); ok {
			parts := strings.Split(strings.TrimSuffix(strings.TrimSuffix(rest, "/"), ".git"), "/")
			if len(parts) == 2 && parts[0] != "" && parts[1] != "" {
				return parts[0] + "/" + parts[1]
			}
		}
	}
	return ""
}

// repoOfURL is owner/name of a github.com URL.
func repoOfURL(url string) string {
	parts := strings.Split(strings.TrimPrefix(url, "https://github.com/"), "/")
	if len(parts) < 2 || !strings.HasPrefix(url, "https://github.com/") {
		return ""
	}
	return parts[0] + "/" + parts[1]
}

// ghIssueURL says whether ticket is a GitHub issue's address.
func ghIssueURL(ticket string) bool {
	parts := strings.Split(strings.TrimPrefix(ticket, "https://github.com/"), "/")
	return strings.HasPrefix(ticket, "https://github.com/") && len(parts) >= 4 && parts[2] == "issues"
}

// gqlString quotes s as a GraphQL string literal.
func gqlString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// ghQuery builds the beat's one GraphQL document: an alias per field, a repository block per repository.
type ghQuery struct {
	fields []ghAsk
	repos  map[string]*ghRepoAsk
	order  []string
}

type ghAsk struct {
	alias, field, key string
	apply             func(json.RawMessage, *ghSnapshot)
}

type ghRepoAsk struct {
	alias string
	asks  []ghAsk
	open  bool
}

func (q *ghQuery) top(field, key string, apply func(json.RawMessage, *ghSnapshot)) {
	q.fields = append(q.fields, ghAsk{alias: "q" + strconv.Itoa(len(q.fields)), field: field, key: key, apply: apply})
}

func (q *ghQuery) repo(slug string) *ghRepoAsk {
	r, ok := q.repos[slug]
	if !ok {
		r = &ghRepoAsk{alias: "r" + strconv.Itoa(len(q.order))}
		q.repos[slug] = r
		q.order = append(q.order, slug)
	}
	return r
}

func (r *ghRepoAsk) ask(field, key string, apply func(json.RawMessage, *ghSnapshot)) {
	r.asks = append(r.asks, ghAsk{alias: "a" + strconv.Itoa(len(r.asks)), field: field, key: key, apply: apply})
}

// openList asks for slug's open PRs, newest and oldest hundred: the stack walk reads them.
func (q *ghQuery) openList(slug string, now time.Time) {
	r := q.repo(slug)
	if r.open {
		return
	}
	r.open = true
	var newest, oldest []ReviewRequest
	collect := func(into *[]ReviewRequest) func(json.RawMessage, *ghSnapshot) {
		return func(raw json.RawMessage, s *ghSnapshot) {
			var v struct{ Nodes []ghCard }
			_ = json.Unmarshal(raw, &v)
			for _, c := range v.Nodes {
				*into = append(*into, ReviewRequest{Number: c.Number, URL: c.URL, Title: c.Title, Head: c.HeadRefName, Base: c.BaseRefName,
					Draft: c.IsDraft, Repo: slug})
			}
		}
	}
	r.ask(`pullRequests(states: OPEN, first: 100, orderBy: {field: CREATED_AT, direction: DESC}) { nodes { ...edge } }`, "", collect(&newest))
	r.ask(`pullRequests(states: OPEN, first: 100, orderBy: {field: CREATED_AT, direction: ASC}) { nodes { ...edge } }`, "open:"+slug,
		func(raw json.RawMessage, s *ghSnapshot) {
			collect(&oldest)(raw, s)
			list := slices.Clone(newest)
			for _, o := range oldest {
				if !slices.ContainsFunc(list, func(r ReviewRequest) bool { return r.Number == o.Number }) {
					list = append(list, o)
				}
			}
			s.open[slug] = list
		})
}

func (q *ghQuery) empty() bool { return len(q.fields) == 0 && len(q.order) == 0 }

// body is the request: the fields, each repository's block, the rate limit and the fragments they use.
func (q *ghQuery) body() []byte {
	var b strings.Builder
	b.WriteString("query { rateLimit { limit remaining resetAt }")
	for _, f := range q.fields {
		fmt.Fprintf(&b, " %s: %s", f.alias, f.field)
	}
	for _, slug := range q.order {
		r := q.repos[slug]
		owner, name, _ := strings.Cut(slug, "/")
		fmt.Fprintf(&b, " %s: repository(owner: %s, name: %s) {", r.alias, gqlString(owner), gqlString(name))
		for _, a := range r.asks {
			fmt.Fprintf(&b, " %s: %s", a.alias, a.field)
		}
		b.WriteString(" }")
	}
	b.WriteString(" }")
	selection := b.String()
	for spread, fragment := range map[string]string{"...card": cardFragment, "...edge": edgeFragment,
		"...threads": "fragment threads on PullRequest { " + threadFields + " }"} {
		if strings.Contains(selection, spread) {
			b.WriteString(" " + fragment)
		}
	}
	out, _ := json.Marshal(map[string]string{"query": b.String()})
	return out
}

// apply hands each alias's answer to its reader; an alias GitHub left out or nulled answers with nothing.
func (q *ghQuery) apply(data map[string]json.RawMessage, s *ghSnapshot, now time.Time) {
	run := func(a ghAsk, raw json.RawMessage) {
		a.apply(raw, s)
		if a.key != "" {
			s.seen[a.key] = now
		}
	}
	for _, f := range q.fields {
		run(f, data[f.alias])
	}
	for _, slug := range q.order {
		r := q.repos[slug]
		var block map[string]json.RawMessage
		_ = json.Unmarshal(data[r.alias], &block)
		for _, a := range r.asks {
			run(a, block[a.alias])
		}
	}
}

// cardFragment is what a card, a deck, the details and the picker read of a pull request.
const cardFragment = `fragment card on PullRequest { number url title body state isDraft isCrossRepository reviewDecision
  mergeable createdAt updatedAt additions deletions headRefName baseRefName author { login } files(first: 100) { nodes { path } }
  latestReviews(first: 50) { nodes { state author { login } } }
  latestOpinionatedReviews(first: 50) { nodes { state author { login } } }
  commits(last: 1) { nodes { commit { statusCheckRollup { contexts(first: 100) { nodes { __typename
    ... on CheckRun { name status conclusion } ... on StatusContext { context state } } } } } } } }`

// edgeFragment is what the stack walk reads of an open pull request.
const edgeFragment = `fragment edge on PullRequest { number url title headRefName baseRefName isDraft }`

// ghCard is one pull request as cardFragment, and threads when asked, read it.
type ghCard struct {
	Number                                  int
	URL, Title, Body, State                 string
	IsDraft, IsCrossRepository              bool
	ReviewDecision, Mergeable               string
	CreatedAt, UpdatedAt                    time.Time
	Additions, Deletions                    int
	HeadRefName, BaseRefName                string
	Author                                  struct{ Login string }
	Files                                   struct{ Nodes []struct{ Path string } }
	LatestReviews, LatestOpinionatedReviews struct{ Nodes []reviewItem }
	Commits                                 struct {
		Nodes []struct {
			Commit struct {
				StatusCheckRollup *struct{ Contexts struct{ Nodes []checkItem } }
			}
		}
	}
	ReviewThreads ghThreads
}

func (c ghCard) pull() ghPull {
	r := ReviewRequest{Number: c.Number, URL: c.URL, Title: c.Title, Author: c.Author.Login, Head: c.HeadRefName, Base: c.BaseRefName,
		Body: c.Body, Additions: c.Additions, Deletions: c.Deletions, Created: c.CreatedAt, Draft: c.IsDraft, Mergeable: c.Mergeable,
		Decision: c.ReviewDecision, Reviews: verdictsOf(c.LatestReviews.Nodes, c.LatestOpinionatedReviews.Nodes), Repo: repoOfURL(c.URL)}
	for _, f := range c.Files.Nodes {
		r.Files = append(r.Files, f.Path)
	}
	if n := c.Commits.Nodes; len(n) > 0 && n[0].Commit.StatusCheckRollup != nil {
		r.Checks = checksOf(n[0].Commit.StatusCheckRollup.Contexts.Nodes)
	}
	return ghPull{ReviewRequest: r, State: c.State, Cross: c.IsCrossRepository, Updated: c.UpdatedAt}
}

// prKey is the store's key for a PR address: https://github.com/<owner>/<name>/pull/<n>, lower case.
func prKey(url string) string {
	owner, name, n, ok := prParts(url)
	if !ok {
		return strings.ToLower(url)
	}
	return strings.ToLower(fmt.Sprintf("https://github.com/%s/%s/pull/%d", owner, name, n))
}
