// SPEC: _spec/internal/dashboard/review-comments.puml
package dashboard

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/proveo-ca/proveo/internal/ui"
)

const reviewReport = "# Review of #128\n\n**Reviewed by:** Fable 5.2\n\nThe limiter is close; two things block it (`internal/run/run.go:3`).\n\n" +
	"## Inline comments\n\n" +
	"- `internal/run/run.go:3:5` [HIGH] The limiter keys by IP,\n  so one NAT shares a bucket. Key by account id.\n" +
	"- `go.mod:2-3` [LOW] Pin the new module.\n" +
	"- `nowhere` is not an anchor\n\n" +
	"## Verdict\n\n- `internal/run/run.go:9` request changes\n"

func TestAnInlineCommentsSectionParsesIntoAnchoredComments(t *testing.T) {
	t.Parallel()
	a := parseAnnotations(reviewReport, "/logs")
	if len(a.comments) != 2 {
		t.Fatalf("comments = %+v", a.comments)
	}
	c := a.comments[0]
	if c.path != "internal/run/run.go" || c.line != 3 || c.col != 5 || c.severity != "HIGH" ||
		c.body != "The limiter keys by IP, so one NAT shares a bucket. Key by account id." {
		t.Errorf("first comment = %+v", c)
	}
	if a.reviewer != "Fable 5.2" {
		t.Errorf("reviewer = %q", a.reviewer)
	}
	if d := a.comments[1]; d.line != 2 || d.end != 3 || d.last() != 3 || d.anchor() != "go.mod:2-3" {
		t.Errorf("a range = %+v (%s)", d, d.anchor())
	}
	var anchored int
	for _, r := range a.refs {
		if r.pos == c.pos && r.col == 5 && r.label == "internal/run/run.go:3:5" {
			anchored++
		}
	}
	if anchored != 1 || len(a.refs) != 4 {
		t.Errorf("each anchor is also a reference, the verdict's line too: %+v", a.refs)
	}
}

// reviewedModel is the sample dashboard with its selected task's report carrying two inline comments.
func reviewedModel(t *testing.T) *dashModel {
	t.Helper()
	m := sampleModel(140, 44, ui.GlyphsSafe)
	report := filepath.Join(t.TempDir(), "report.md")
	if err := os.WriteFile(report, []byte(reviewReport), 0o600); err != nil {
		t.Fatal(err)
	}
	task := &m.data.Tasks[m.selected]
	task.Report, task.Notes = report, parseAnnotations(reviewReport, filepath.Dir(report))
	return m
}

func openPreview(m *dashModel, path, before, after string) {
	m.preview, m.focus, m.previewPath = true, 2, path
	m.previewRequest++
	m.Update(previewEvent{m.previewRequest, newPreviewDoc(path, Sides{Before: before, After: after})})
}

func TestCommentedLinesAreUnderlinedWithAMarkInFileAndDiff(t *testing.T) {
	m := reviewedModel(t)
	after := "package run\n\nfunc Run() {}\nfunc Stop() {}\n"
	openPreview(m, "internal/run/run.go", "package run\n\nfunc Run() {}\n", after)
	rows := m.renderPreview(100, 12)
	line3 := ""
	for _, r := range rows {
		if strings.Contains(ansi.Strip(r), "func Run()") {
			line3 = r
		}
	}
	if !strings.Contains(ansi.Strip(line3), "3◆") || !isUnderlined(line3) {
		t.Errorf("line 3 carries the mark and the underline: %q", line3)
	}
	for _, r := range rows {
		if strings.Contains(ansi.Strip(r), "func Stop()") && isUnderlined(r) {
			t.Errorf("an uncommented line is plain: %q", r)
		}
	}
	m.Update(tea.KeyPressMsg{Code: 'd', Text: "d"})
	diff := ansi.Strip(strings.Join(m.renderPreview(100, 12), "\n"))
	if !strings.Contains(diff, "3◆") {
		t.Errorf("the diff marks the commented line too:\n%s", diff)
	}
}

func TestTShowsTheCommentNStepsAndEnterReadsItInTheReport(t *testing.T) {
	m := reviewedModel(t)
	openPreview(m, "internal/run/run.go", "", "package run\n\nfunc Run() {}\n")
	if out := ansi.Strip(m.footer(140)); !strings.Contains(out, "t agentic review") {
		t.Errorf("the footer offers the review: %s", out)
	}
	m.Update(tea.KeyPressMsg{Code: 't', Text: "t"})
	card := ansi.Strip(strings.Join(m.right().render(100, 20), "\n"))
	for _, want := range []string{"╭─ Fable 5.2 on Codex ─", "[HIGH] internal/run/run.go:3:5 · 2 of 2", "one NAT shares a bucket", "↵ report"} {
		if !strings.Contains(card, want) {
			t.Errorf("the card lacks %q:\n%s", want, card)
		}
	}
	before := m.previewRequest
	m.Update(tea.KeyPressMsg{Code: 'n', Text: "n"})
	if m.reviewAt != 0 || m.previewRequest == before || m.previewLine != 2 {
		t.Errorf("n wraps to go.mod's comment, first by path, and opens it at line 2: at %d, line %d", m.reviewAt, m.previewLine)
	}
	if !strings.Contains(ansi.Strip(m.footer(140)), "n p next / previous comment") {
		t.Errorf("while the card shows, the footer names its keys: %s", ansi.Strip(m.footer(140)))
	}
	m.Update(tea.KeyPressMsg{Code: 'p', Text: "p"})
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.report == nil || m.reviewOpen || m.preview {
		t.Fatalf("↵ reads the comment in the report: report %v, card %v", m.report != nil, m.reviewOpen)
	}
	m.renderReport(100, 30)
	if ref := m.report.refs[m.reportAt]; ref.label != "internal/run/run.go:3:5" {
		t.Errorf("the report opens on the comment's anchor, got %q", ref.label)
	}
}

func TestTheTreePinsTheReportAndCountsEachFilesComments(t *testing.T) {
	m := reviewedModel(t)
	m.focus = 1
	rows := m.fileTree().rows()
	if len(rows) == 0 || !rows[0].node.report {
		t.Fatalf("the report is the first row: %+v", rows)
	}
	tree := ansi.Strip(strings.Join(m.renderFiles(60, 30), "\n"))
	for _, want := range []string{"◆ report.md  2 comments", "run.go ◆1", "go.mod ◆1"} {
		if !strings.Contains(tree, want) {
			t.Errorf("the tree lacks %q:\n%s", want, tree)
		}
	}
	m.fileTree().at = rows[0].node.path
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.report == nil || m.report.file != m.task().Report {
		t.Error("↵ on the pinned row opens the report")
	}
}

func TestATaskWithoutCommentsSaysSoOnT(t *testing.T) {
	m := sampleModel(140, 44, ui.GlyphsSafe)
	openPreview(m, "go.mod", "", "module x\n")
	m.Update(tea.KeyPressMsg{Code: 't', Text: "t"})
	if m.reviewOpen || !strings.Contains(m.status, "No review comments") {
		t.Errorf("t on a task with no comments says so: %q", m.status)
	}
	if strings.Contains(ansi.Strip(m.footer(140)), "agentic review") {
		t.Error("the footer offers no review a task does not have")
	}
}

func TestEveryReviewAsksForTheAnchoredCommentSection(t *testing.T) {
	t.Parallel()
	for _, tpl := range defaultReviewTemplates {
		p := renderReviewPrompt(tpl, ReviewRequest{URL: "https://github.com/acme/api/pull/128", Number: 128}, "")
		if !strings.Contains(p, "## Inline comments") || !strings.Contains(p, "path:line[:col][-end]") {
			t.Errorf("%s does not ask for the anchored comments proveo underlines", tpl.Name)
		}
	}
	example := "## Inline comments\n- `api/limits.go:42:7` [HIGH] keys by IP\n"
	if c := parseAnnotations(example, "").comments; len(c) != 1 || c[0].col != 7 {
		t.Errorf("the format the prompt names parses: %+v", c)
	}
}

func isUnderlined(s string) bool {
	return strings.Contains(s, "\x1b[4m") || strings.Contains(s, "\x1b[4;")
}

const threadsJSON = `{"data":{"repository":{"pullRequest":{"reviewThreads":{"nodes":[
 {"isResolved":false,"isOutdated":false,"path":"internal/run/run.go","line":3,"startLine":null,"originalLine":3,"originalStartLine":null,
  "comments":{"nodes":[
   {"body":"Why not key by account?","url":"https://github.com/acme/api/pull/128#discussion_r1","author":{"login":"spolk","__typename":"User","name":"Spencer Polk"}},
   {"body":"Agreed,\nfixing.","url":"https://github.com/acme/api/pull/128#discussion_r2","author":{"login":"dana","__typename":"User","name":""}}]}},
 {"isResolved":true,"isOutdated":true,"path":"go.mod","line":null,"startLine":null,"originalLine":5,"originalStartLine":3,
  "comments":{"nodes":[
   {"body":"Pin this.","url":"https://github.com/acme/api/pull/128#discussion_r3","author":{"login":"copilot-pull-request-reviewer","__typename":"Bot","name":""}}]}}
]}}}}}`

func TestGitHubThreadsCarryTheirAuthorsStateAndReplies(t *testing.T) {
	t.Parallel()
	cs := parseThreads([]byte(threadsJSON))
	if len(cs) != 2 {
		t.Fatalf("threads = %+v", cs)
	}
	a, b := cs[0], cs[1]
	if a.author != "Spencer Polk" || a.line != 3 || a.pos != -1 || a.outdated || a.resolved || len(a.replies) != 1 ||
		a.replies[0].author != "@dana" || a.replies[0].body != "Agreed, fixing." || a.url == "" {
		t.Errorf("an open thread = %+v", a)
	}
	if b.author != "Copilot" || !b.outdated || !b.resolved || b.line != 3 || b.end != 5 {
		t.Errorf("an outdated, resolved range falls back to its original lines = %+v", b)
	}
	if o, n, num, ok := prParts("https://github.com/acme/api/pull/128/files"); !ok || o != "acme" || n != "api" || num != 128 {
		t.Errorf("prParts = %s %s %d %v", o, n, num, ok)
	}
	if _, _, _, ok := prParts("https://linear.app/acme/issue/CONN-1"); ok {
		t.Error("a non-PR URL has no threads")
	}
}

func TestPRThreadsAskGHForTheRightPullRequest(t *testing.T) {
	path, gh := ghPath, ghCommand
	t.Cleanup(func() { ghPath, ghCommand = path, gh })
	ghPath = func() error { return nil }
	var args []string
	ghCommand = func(_ string, _ string, a ...string) ([]byte, error) { args = a; return []byte(threadsJSON), nil }
	if cs := prThreads("/repo", "https://github.com/acme/api/pull/128"); len(cs) != 2 {
		t.Fatalf("threads = %+v", cs)
	}
	joined := strings.Join(args, " ")
	for _, want := range []string{"api graphql", "owner=acme", "name=api", "number=128", "reviewThreads", "isOutdated"} {
		if !strings.Contains(joined, want) {
			t.Errorf("gh %s lacks %q", joined, want)
		}
	}
}

func TestTheCardNamesAPersonAndMarksAnOutdatedResolvedThread(t *testing.T) {
	m := reviewedModel(t)
	task := m.task()
	m.metadata[metadataKey(task)] = taskMetadata{id: task.ID, key: metadataKey(task), threads: parseThreads([]byte(threadsJSON))}
	if got := len(m.commentsOf(task)); got != 4 {
		t.Fatalf("the report's two comments and the PR's two threads: %d", got)
	}
	openPreview(m, "go.mod", "", "module x\n\ngo 1.26\nrequire y v1\n")
	m.Update(tea.KeyPressMsg{Code: 't', Text: "t"})
	var opened string
	m.opener = func(p string) error { opened = p; return nil }
	for range 4 {
		card := ansi.Strip(strings.Join(m.right().render(100, 24), "\n"))
		if strings.Contains(card, "Copilot") {
			if !strings.Contains(card, "Outdated") || !strings.Contains(card, "Resolved") || !strings.Contains(card, "↵ on GitHub") {
				t.Errorf("Copilot's thread is marked outdated and resolved and opens on GitHub:\n%s", card)
			}
			if _, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter}); cmd != nil {
				m.Update(cmd())
			}
			if opened != "https://github.com/acme/api/pull/128#discussion_r3" {
				t.Errorf("↵ opened %q", opened)
			}
			return
		}
		m.Update(tea.KeyPressMsg{Code: 'n', Text: "n"})
	}
	t.Fatal("no card named Copilot")
}

func TestEveryReviewNamesItsModel(t *testing.T) {
	t.Parallel()
	p := renderReviewPrompt(defaultReviewTemplates[0], ReviewRequest{URL: "https://github.com/acme/api/pull/1", Number: 1}, "")
	if !strings.Contains(p, "Reviewed by:") {
		t.Error("the prompt must ask the agent to name its model")
	}
	if got := parseAnnotations("Reviewed by: Fable 5.2\n", "").reviewer; got != "Fable 5.2" {
		t.Errorf("the line the prompt asks for parses: %q", got)
	}
}
