// SPEC: _spec/internal/dashboard/provider-heartbeat.puml
package dashboard

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

// linearIssuesPerBeat caps the Linear issues one beat asks for; the rest wait, the longest unread first.
const linearIssuesPerBeat = 40

// linSnapshot is Linear as the beats answered it, per token variable; a beat copies it and never changes it after.
type linSnapshot struct {
	issues    map[string]linearIssue // token variable \x00 identifier → the issue
	assigned  map[string][]task      // token variable \x00 picker source key → the issues it lists
	seen      map[string]time.Time   // token variable \x00 demand key → when a beat answered it
	notes     map[string]string      // token variable → why Linear could not answer
	failed    bool                   // a request of the beat failed
	limit     int                    // the requests or complexity points an hour, whichever runs out first
	remaining int
	reset     time.Time
}

func (s *linSnapshot) clone() *linSnapshot {
	if s == nil {
		return &linSnapshot{issues: map[string]linearIssue{}, assigned: map[string][]task{}, seen: map[string]time.Time{},
			notes: map[string]string{}}
	}
	c := *s
	c.issues, c.assigned, c.seen, c.notes = maps.Clone(s.issues), maps.Clone(s.assigned), maps.Clone(s.seen), map[string]string{}
	c.failed, c.limit, c.remaining, c.reset = false, 0, 0, time.Time{}
	return &c
}

// answered says whether a beat answered key for the token, or Linear cannot be asked with it.
func (s *linSnapshot) answered(tokenVar, key string) bool {
	if s == nil {
		return false
	}
	_, ok := s.seen[tokenVar+"\x00"+key]
	return ok || s.notes[tokenVar] != ""
}

func (s *linSnapshot) rateWait(now time.Time) time.Duration {
	if s == nil || s.limit == 0 || s.remaining*10 >= s.limit || !s.reset.After(now) {
		return 0
	}
	return min(s.reset.Sub(now), time.Hour)
}

// issue is the Linear issue id as the workspace key reads it.
func (s *linSnapshot) issue(id string) linearIssue {
	if s == nil || id == "" {
		return linearIssue{}
	}
	return s.issues[linearKey+"\x00"+strings.ToUpper(id)]
}

// assignedTo is what a picker source lists; false until a beat answers it.
func (s *linSnapshot) assignedTo(tokenVar, key string) ([]task, string, bool) {
	if s == nil {
		return nil, "", false
	}
	if note := s.notes[tokenVar]; note != "" {
		return nil, note, true
	}
	tasks, ok := s.assigned[tokenVar+"\x00"+key]
	return tasks, "", ok
}

// linearPost sends one GraphQL request to Linear; its answer and headers come back whatever the status.
var linearPost = func(token string, body []byte) ([]byte, http.Header, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.linear.app/graphql", bytes.NewReader(body))
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	out, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err == nil && resp.StatusCode != http.StatusOK {
		err = fmt.Errorf("linear answered %s", resp.Status)
	}
	return out, resp.Header, err
}

// linearKey is the token variable the cards read Linear with: the environment's, else the workspace .env's, kept host-only.
const linearKey = "LINEAR_API_KEY"

// fetchLinear asks Linear for every token's demand, one request per token, and folds the answers into a copy of prev.
func fetchLinear(prev *linSnapshot, d demand, cwd string, now time.Time) *linSnapshot {
	s := prev.clone()
	for _, tokenVar := range slices.Sorted(maps.Keys(d.linear)) {
		l := d.linear[tokenVar]
		if len(l.ids) == 0 && len(l.assigned) == 0 {
			continue
		}
		token := tokenFor(cwd, tokenVar)
		if token == "" {
			s.notes[tokenVar] = fmt.Sprintf("set %s in the workspace .env or the environment to list your assigned issues", tokenVar)
			continue
		}
		ids := s.rotate(tokenVar, l.ids)
		keys := slices.Sorted(maps.Keys(l.assigned))
		out, header, err := linearPost(token, linearBody(ids, keys, l.assigned))
		s.rate(header)
		var v struct {
			Data   map[string]json.RawMessage
			Errors []struct{ Message string }
		}
		if json.Unmarshal(out, &v) != nil || v.Data == nil {
			if len(v.Errors) > 0 {
				err = errors.New("linear: " + v.Errors[0].Message)
			}
			s.failed, s.notes[tokenVar] = true, safeText(firstNonEmpty(errText(err), "linear: no answer"))
			continue
		}
		for i, id := range ids {
			id = strings.ToUpper(id)
			s.issues[tokenVar+"\x00"+id] = decodeLinearIssue(v.Data["i"+strconv.Itoa(i)])
			s.seen[tokenVar+"\x00issue:"+id] = now
		}
		for j, key := range keys {
			s.assigned[tokenVar+"\x00"+key] = decodeAssigned(v.Data["a"+strconv.Itoa(j)])
			s.seen[tokenVar+"\x00assigned:"+key] = now
		}
	}
	return s
}

// rotate is at most linearIssuesPerBeat of ids, the ones no beat read first, then the longest unread.
func (s *linSnapshot) rotate(tokenVar string, ids []string) []string {
	out := slices.Clone(ids)
	slices.SortStableFunc(out, func(a, b string) int {
		return s.seen[tokenVar+"\x00issue:"+strings.ToUpper(a)].Compare(s.seen[tokenVar+"\x00issue:"+strings.ToUpper(b)])
	})
	return out[:min(len(out), linearIssuesPerBeat)]
}

// rate keeps whichever of the request and complexity budgets has the smaller share left.
func (s *linSnapshot) rate(h http.Header) {
	for _, kind := range []string{"Requests", "Complexity"} {
		limit, _ := strconv.Atoi(h.Get("X-RateLimit-" + kind + "-Limit"))
		remaining, err := strconv.Atoi(h.Get("X-RateLimit-" + kind + "-Remaining"))
		reset, _ := strconv.ParseInt(h.Get("X-RateLimit-"+kind+"-Reset"), 10, 64)
		if limit == 0 || err != nil {
			continue
		}
		if s.limit == 0 || remaining*s.limit < s.remaining*limit {
			s.limit, s.remaining, s.reset = limit, remaining, time.UnixMilli(reset)
		}
	}
}

// linearBody is the beat's Linear query: an alias per issue, an alias per picker source's assigned list.
func linearBody(ids, keys []string, hides map[string][]string) []byte {
	var b strings.Builder
	b.WriteString("query {")
	for i, id := range ids {
		fmt.Fprintf(&b, " i%d: issue(id: %s) { ...issue }", i, gqlString(strings.ToUpper(id)))
	}
	for j, key := range keys {
		filter := ""
		if hide := hides[key]; len(hide) > 0 {
			h, _ := json.Marshal(hide)
			filter = fmt.Sprintf(", filter: { state: { type: { nin: %s } } }", h)
		}
		fmt.Fprintf(&b, " a%d: viewer { assignedIssues(first: 100, orderBy: updatedAt%s) { nodes { identifier title url updatedAt state { name type } } } }", j, filter)
	}
	b.WriteString(" }")
	if len(ids) > 0 {
		b.WriteString(" " + linearIssueFragment)
	}
	out, _ := json.Marshal(map[string]string{"query": b.String()})
	return out
}

// linearIssueFragment reads one issue and the relations that point at it: an inverse "blocks" is a blocker.
const linearIssueFragment = `fragment issue on Issue { identifier title description url createdAt
  inverseRelations(first: 50) { nodes { type issue { identifier title url state { name type } } } } }`

func decodeLinearIssue(raw json.RawMessage) linearIssue {
	var v struct {
		linearIssue
		InverseRelations struct {
			Nodes []struct {
				Type  string
				Issue struct {
					Identifier, Title, URL string
					State                  struct{ Name, Type string }
				}
			}
		}
	}
	if json.Unmarshal(raw, &v) != nil {
		return linearIssue{}
	}
	out := v.linearIssue
	for _, n := range v.InverseRelations.Nodes {
		if st := n.Issue.State.Type; n.Type == "blocks" && st != "completed" && st != "canceled" {
			out.BlockedBy = append(out.BlockedBy, linearRef{Identifier: n.Issue.Identifier, Title: n.Issue.Title, URL: n.Issue.URL,
				State: n.Issue.State.Name, StateType: st})
		}
	}
	return out
}

// decodeAssigned is an assigned list as picker tasks: started work first, then unstarted, triage and backlog, each newest first.
func decodeAssigned(raw json.RawMessage) []task {
	var v struct {
		AssignedIssues struct {
			Nodes []struct {
				Identifier, Title, URL string
				UpdatedAt              time.Time
				State                  struct{ Name, Type string }
			}
		}
	}
	_ = json.Unmarshal(raw, &v)
	order := map[string]int{"started": 0, "unstarted": 1, "triage": 2, "backlog": 3}
	rank := func(t task) int {
		if r, ok := order[t.fields["type"]]; ok {
			return r
		}
		return 9
	}
	var tasks []task
	for _, n := range v.AssignedIssues.Nodes {
		tone := ""
		if n.State.Type == "started" {
			tone = "ok"
		}
		tasks = append(tasks, task{fields: map[string]string{"id": n.Identifier, "title": n.Title, "url": n.URL,
			"status": n.State.Name, "type": n.State.Type, "task": n.Identifier + ": " + n.Title}, tone: tone, sort: n.UpdatedAt})
	}
	slices.SortStableFunc(tasks, func(a, b task) int {
		if d := rank(a) - rank(b); d != 0 {
			return d
		}
		return b.sort.Compare(a.sort)
	})
	return tasks
}
