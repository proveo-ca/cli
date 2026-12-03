// SPEC: _spec/internal/dashboard/workspace-instances.puml
package dashboard

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

type taskMetadata struct {
	id, key, excerpt string
	pr               prInfo   // the first PR, with every PR's tickets and the first plan; or why none was read
	prs              []prInfo // every PR the task's branches have
	branches         string   // the working branches the PRs were read for
	linear           linearIssue
	plan             planInfo            // the plan the task follows, with what it waits on
	planRefs         map[string]planInfo // the plans it waits on, by graph key
	threads          []comment           // the review threads of the task's PR on GitHub
	stack            []stackPR           // the stack of PRs the task's PR sits in, base first; nil when it stands alone
	heads            []string            // the branches the PRs were looked up by, the sandbox's own included
	beat             int                 // the heartbeat the metadata was derived from
	at               time.Time
}

type linearIssue struct {
	Identifier, Title, Description, URL, CreatedAt string
	BlockedBy                                      []linearRef // the open issues Linear says block this one
}

// linearRef is another issue as a relation names it.
type linearRef struct{ Identifier, Title, URL, State, StateType string }

var linearID = regexp.MustCompile(`^[A-Z][A-Z0-9]*-[0-9]+$`)
var linearIDInLabel = regexp.MustCompile(`(?i)\b[A-Z][A-Z0-9]*-[0-9]+\b`)

func linearIdentifier(t Task) string {
	if linearID.MatchString(t.Ticket) {
		return t.Ticket
	}
	if u, err := url.Parse(t.Ticket); err == nil && u.Scheme == "https" && u.Host == "linear.app" {
		_, tail, _ := strings.Cut(u.Path, "/issue/")
		id, _, _ := strings.Cut(tail, "/")
		return id
	}
	if t.Ticket != "" {
		return ""
	}
	for _, text := range []string{t.Branch, t.Title} {
		if id := linearIDInLabel.FindString(text); id != "" {
			return strings.ToUpper(id)
		}
	}
	return ""
}

func metadataKey(t Task) string {
	return t.ID + "\x00" + t.Ticket + "\x00" + t.Repo + "\x00" + t.Branch + "\x00" + t.Tip
}

// readMetadata derives the task's PRs, threads, stack, issue and plan from the last heartbeat; it asks no provider.
func (m *dashModel) readMetadata(t Task) tea.Cmd {
	if t.ID == "" || m.metadataPending || m.sbxTab || t.Review != nil {
		return nil
	}
	cacheKey := metadataKey(t)
	if cached, ok := m.metadata[cacheKey]; ok && cached.beat == m.beat.seq && time.Since(cached.at) < time.Minute {
		return nil
	}
	cwd, plans, bases, gh, lin, seq := m.CWD, m.planSource(), m.stackBases(), m.beat.gh, m.beat.lin, m.beat.seq
	m.metadataPending = true
	return func() tea.Msg {
		meta := deriveMetadata(t, cwd, plans, bases, gh, lin)
		meta.key, meta.beat = cacheKey, seq
		return meta
	}
}

// deriveMetadata reads t's metadata out of the heartbeat's snapshots and the workspace's plans.
func deriveMetadata(t Task, cwd string, plans pickSource, bases []string, gh *ghSnapshot, lin *linSnapshot) taskMetadata {
	meta := taskMetadata{id: t.ID, key: metadataKey(t), at: time.Now(), branches: strings.Join(t.Branches, ",")}
	meta.excerpt = gh.issueBody(t.Ticket)
	meta.heads, meta.prs, meta.pr = branchPRs(t, cwd, gh)
	meta.plan, meta.planRefs = readTaskPlan(cwd, plans, t.Ticket, meta.pr.Plan)
	prURL := meta.pr.URL
	if strings.Contains(t.Ticket, "/pull/") {
		prURL = t.Ticket
	}
	meta.threads = gh.threadsOf(prURL)
	meta.stack = gh.stackFor(prURL, bases)
	linear := linearIdentifier(t)
	if linear == "" && len(meta.pr.Tickets) > 0 {
		linear = meta.pr.Tickets[0]
	}
	if meta.linear = lin.issue(linear); meta.linear.Description != "" {
		meta.excerpt = meta.linear.Description
	}
	return meta
}

// branchPRs is the branches looked up, every PR they have, and the first PR with all their tickets and the first plan.
func branchPRs(t Task, cwd string, gh *ghSnapshot) ([]string, []prInfo, prInfo) {
	if t.Git == "GitLab" {
		pr := gitlabMR(t)
		if pr.Number == 0 {
			return nil, nil, pr
		}
		return nil, []prInfo{pr}, pr
	}
	heads := t.Branches
	if len(heads) == 0 {
		heads = branches(readGuestWork(t))
	}
	heads = taskHeads(Task{Branches: heads, Branch: t.Branch}, nil)
	dir := firstNonEmpty(t.Repo, cwd)
	prs, note := gh.prsFor(dir, heads)
	if len(prs) == 0 {
		return heads, nil, prInfo{Note: note}
	}
	first := prs[0]
	for _, p := range prs[1:] {
		for _, id := range p.Tickets {
			if !slices.Contains(first.Tickets, id) {
				first.Tickets = append(first.Tickets, id)
			}
		}
		if first.Plan == "" {
			first.Plan = p.Plan
		}
	}
	return heads, prs, first
}

func gitlabMR(t Task) prInfo {
	switch t.Git {
	case "GitLab":
		b, err := providerCommand(t.Repo, "glab", "mr", "list", "--source-branch", t.Branch, "--all", "--output", "json")
		var p []struct {
			IID   int
			Draft bool
		}
		if err == nil && json.Unmarshal(b, &p) == nil && len(p) > 0 {
			return prInfo{Number: p[0].IID, State: "OPEN", Draft: p[0].Draft}
		}
		return prInfo{}
	}
	return prInfo{}
}

// providerCommand runs a provider CLI with a 3 s budget and its prompts off.
func providerCommand(dir, bin string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GH_PROMPT_DISABLED=1", "GLAB_NO_PROMPT=1")
	cmd.WaitDelay = time.Second
	return cmd.Output()
}
