// SPEC: _spec/internal/dashboard/workspace-instances.puml
package dashboard

import (
	"fmt"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"time"
)

// prInfo is a task's pull request, or why none can be read.
type prInfo struct {
	Number  int
	URL     string
	State   string // OPEN, MERGED or CLOSED
	Draft   bool
	Review  string    // APPROVED, CHANGES_REQUESTED, REVIEW_REQUIRED or ""
	Reviews prReviews // each reviewer's latest opinion
	Note    string    // why there is no PR status, e.g. gh is missing
	Head    string    // the branch the PR was found by
	Base    string    // the branch the PR merges into
	Title   string
	Tickets []string // Linear issues the PR names, strongest mention first
	Plan    string   // the plan the PR follows: a link or a repo path
	Created time.Time
	Links   []string // the links its description carries, artifacts among them
}

// label is "#104 · draft", "#104 · approved", "#104 · merged".
func (p prInfo) label() string {
	if p.Number == 0 {
		return ""
	}
	state := "open"
	switch {
	case p.State == "MERGED":
		state = "merged"
	case p.State == "CLOSED":
		state = "closed"
	case p.Draft:
		state = "draft"
	case p.Review == "APPROVED":
		state = "approved"
	case p.Review == "CHANGES_REQUESTED":
		state = "changes requested"
	case p.Review == "REVIEW_REQUIRED":
		state = "review pending"
	}
	return fmt.Sprintf("#%d · %s", p.Number, state)
}

// stateWord is "merged", "closed" or "open" in its state's tone; "" while the state is unknown.
func (p prInfo) stateWord() string {
	switch p.State {
	case "MERGED":
		return successText.Render("merged")
	case "CLOSED":
		return muted.Render("closed")
	case "OPEN":
		return brand.Render("open")
	}
	return ""
}

// allPRs is every PR the task's branches have, else the one PR read.
func (meta taskMetadata) allPRs() []prInfo {
	if len(meta.prs) == 0 && meta.pr.Number != 0 {
		return []prInfo{meta.pr}
	}
	return meta.prs
}

// ghPath says whether gh is installed.
var ghPath = func() error { _, err := exec.LookPath("gh"); return err }

func boolRank(b bool) int {
	if b {
		return 1
	}
	return 0
}

var (
	linearURLRef   = regexp.MustCompile(`linear\.app/[^/\s]+/issue/([A-Za-z][A-Za-z0-9]{1,9}-\d{1,6})`)
	linearMagicRef = regexp.MustCompile(`(?i)\b(?:fix(?:es|ed)?|close[sd]?|resolve[sd]?|part of|related to|refs?|contributes to)\s+([A-Z][A-Z0-9]{1,9}-\d{1,6})\b`)
	linearBareRef  = regexp.MustCompile(`\b([A-Z][A-Z0-9]{1,9}-\d{1,6})\b`)
	linearBranch   = regexp.MustCompile(`(?i)(?:^|[/_])([a-z][a-z0-9]{1,9}-\d{1,6})(?:[-_]|$)`)
	planLine       = regexp.MustCompile(`(?im)^[\s>*_-]*plan[*_]*\s*:\s*(.+)$`)
	mdLink         = regexp.MustCompile(`\[[^\]]*\]\(([^)\s]+)\)`)
	planPath       = regexp.MustCompile(`(?:https?://\S+/)?_spec/_plans/[A-Za-z0-9._/-]+\.(?:md|markdown|puml)`)
	// notTicket holds keys of identifiers that look like issue IDs and are not.
	notTicket = map[string]bool{"UTF": true, "ISO": true, "SHA": true, "RFC": true, "TLS": true, "SSL": true, "HTTP": true,
		"AES": true, "RSA": true, "CVE": true, "ES": true, "PR": true, "GPT": true, "WCAG": true, "IPV": true, "UUID": true}
)

// linearRefs lists the Linear issues a PR names: links, closing keywords, the title, the branch, then the prose.
func linearRefs(title, branch, body string) []string {
	var out []string
	add := func(id string) {
		id = strings.ToUpper(id)
		key, _, _ := strings.Cut(id, "-")
		if !notTicket[key] && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	for _, re := range []*regexp.Regexp{linearURLRef, linearMagicRef} {
		for _, m := range re.FindAllStringSubmatch(title+"\n"+body, -1) {
			add(m[1])
		}
	}
	for _, m := range linearBareRef.FindAllStringSubmatch(title, -1) {
		add(m[1])
	}
	if m := linearBranch.FindStringSubmatch(branch); m != nil {
		add(m[1])
	}
	for _, m := range linearBareRef.FindAllStringSubmatch(body, -1) {
		add(m[1])
	}
	return out
}

// planRef is the plan a PR follows: its "Plan:" line, else a _spec/_plans path or link in the body, else a plan it changes.
func planRef(body string, files []string) string {
	if m := planLine.FindStringSubmatch(body); m != nil {
		value := strings.TrimSpace(m[1])
		if l := mdLink.FindStringSubmatch(value); l != nil {
			value = l[1]
		}
		if value = strings.Trim(strings.Fields(value + " ")[0], "`<>\"'"); value != "" {
			return value
		}
	}
	if p := planPath.FindString(body); p != "" {
		return p
	}
	for _, f := range files {
		if planPath.MatchString(f) {
			return f
		}
	}
	return ""
}

var bodyLink = regexp.MustCompile(`https?://[^\s<>()\[\]"'` + "`" + `]+`)

// prLinks are the description's links in order, its own URL and image links left out, 32 at most; dashboard.yml's
// link rules apply when they are shown.
func prLinks(body, self string) []string {
	var out []string
	for _, u := range bodyLink.FindAllString(body, -1) {
		u = strings.TrimRight(u, ".,;:!?*_")
		lower := strings.ToLower(u)
		if u == self || strings.HasSuffix(lower, ".png") || strings.HasSuffix(lower, ".gif") || strings.HasSuffix(lower, ".jpg") ||
			strings.Contains(lower, "/user-attachments/assets/") || slices.Contains(out, u) {
			continue
		}
		if out = append(out, u); len(out) == 32 {
			break
		}
	}
	return out
}
