//go:build e2e && !windows

// SPEC: _spec/internal/dashboard/review-requests.puml
package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/proveo-ca/proveo/internal/schedule"
)

const reviewBaseGh = `#!/bin/sh
case "$1 $2" in
"api graphql")
  cat >/dev/null
  printf '%s\n' '{"data":{"q0":{"nodes":[{"number":12,"url":"https://github.com/acme/app/pull/12","title":"Snowflake incremental","author":{"login":"ana"},"headRefName":"feature","baseRefName":"dev","body":"","state":"OPEN","files":{"nodes":[{"path":"feature.go"}]},"additions":1,"deletions":0,"createdAt":"2026-12-01T00:00:00Z","isDraft":false,"mergeable":"MERGEABLE","reviewDecision":"REVIEW_REQUIRED","latestReviews":{"nodes":[]},"latestOpinionatedReviews":{"nodes":[]},"commits":{"nodes":[]}}]}}}' ;;
*) exit 1 ;;
esac
`

const reviewBaseSbx = `#!/bin/sh
case "$1" in
settings) printf '{"value":"32g"}\n' ;;
df|daemon) printf '{}\n' ;;
ls) printf '[]\n' ;;
esac
`

func TestReviewChangesMatchGitHubDespiteAStaleBaseOnTmux(t *testing.T) {
	requireTmux(t)
	bin := buildProveo(t)
	home, tools, dir := t.TempDir(), t.TempDir(), t.TempDir()
	origin, work := filepath.Join(dir, "origin"), filepath.Join(dir, "work")
	git := func(wd string, args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", wd, "-c", "user.email=t@e", "-c", "user.name=t"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	commit := func(name string) string {
		t.Helper()
		writeFile(t, filepath.Join(origin, name), []byte(name+"\n"))
		git(origin, "add", "-A")
		git(origin, "commit", "-qm", name)
		return git(origin, "rev-parse", "HEAD")
	}
	git(dir, "init", "-q", "-b", "dev", origin)
	staleDev := commit("base.txt")
	git(dir, "clone", "-q", origin, work)
	git(work, "config", "remote.origin.gh-resolved", "acme/app")
	commit("landed1.go")
	commit("landed2.go")
	git(origin, "checkout", "-q", "-b", "feature", staleDev)
	commit("feature.go")
	git(origin, "merge", "-q", "--no-edit", "dev")
	git(origin, "update-ref", "refs/pull/12/head", git(origin, "rev-parse", "HEAD"))
	git(origin, "checkout", "-q", "dev")
	for name, body := range map[string]string{"gh": reviewBaseGh, "sbx": reviewBaseSbx} {
		if err := os.WriteFile(filepath.Join(tools, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	sess := schedule.NewTmux("review-base", dashboardTmux(t))
	err := sess.Start(160, 40, "env", "TERM=xterm-256color", "COLORTERM=truecolor", "NO_COLOR=0", "PROVEO_HOME="+home,
		"PROVEO_STATE_ROOT="+home, "PROVEO_SBX_STORAGE="+home, "PATH="+tools+string(os.PathListSeparator)+os.Getenv("PATH"),
		"sh", "-c", `cd "$1" && exec "$2"`, "sh", work, bin)
	if err != nil {
		t.Fatal(err)
	}
	waitDashboardPane(t, sess, "Snowflake incremental")
	frame := waitDashboardPane(t, sess, "vs origin/dev")
	var summary string
	for line := range strings.SplitSeq(frame, "\n") {
		if strings.Contains(line, "vs origin/dev") {
			summary = line
		}
	}
	if !strings.Contains(summary, "1 files") || !strings.Contains(frame, "feature.go") || strings.Contains(frame, "landed") {
		t.Fatalf("the review's Changes must list feature.go alone, as GitHub does, not dev's landed files behind a stale origin/dev:\n%s", frame)
	}
	if got := git(work, "rev-parse", "origin/dev"); got != staleDev {
		t.Errorf("origin/dev = %s; the dashboard must leave the operator's remote-tracking ref at %s", got, staleDev)
	}
}
