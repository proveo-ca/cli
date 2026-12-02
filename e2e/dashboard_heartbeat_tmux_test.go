//go:build e2e && !windows

// SPEC: _spec/internal/dashboard/provider-heartbeat.puml
package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/proveo-ca/proveo/internal/schedule"
)

// heartbeatGh logs every call and answers the beat's review search: one PR approved, one with changes requested.
const heartbeatGh = `#!/bin/sh
printf '%s\n' "$*" >> "$GH_LOG"
case "$1 $2" in
"api graphql")
  cat >/dev/null
  printf '%s\n' '{"data":{"rateLimit":{"limit":5000,"remaining":4990,"resetAt":"2030-01-01T00:00:00Z"},"q0":{"nodes":[
{"number":21,"url":"https://github.com/acme/app/pull/21","title":"Meter usage per account","author":{"login":"ana"},"headRefName":"meter","baseRefName":"main","body":"","state":"OPEN","files":{"nodes":[{"path":"meter.go"}]},"additions":3,"deletions":0,"createdAt":"2026-12-01T00:00:00Z","isDraft":false,"mergeable":"MERGEABLE","reviewDecision":"APPROVED","latestReviews":{"nodes":[{"state":"COMMENTED","author":{"login":"kai"}}]},"latestOpinionatedReviews":{"nodes":[{"state":"APPROVED","author":{"login":"kai"}}]},"commits":{"nodes":[]}},
{"number":22,"url":"https://github.com/acme/app/pull/22","title":"Export invoices","author":{"login":"dana"},"headRefName":"export","baseRefName":"main","body":"","state":"OPEN","files":{"nodes":[{"path":"export.go"}]},"additions":5,"deletions":1,"createdAt":"2026-12-01T01:00:00Z","isDraft":false,"mergeable":"MERGEABLE","reviewDecision":"CHANGES_REQUESTED","latestReviews":{"nodes":[]},"latestOpinionatedReviews":{"nodes":[{"state":"CHANGES_REQUESTED","author":{"login":"lee"}}]},"commits":{"nodes":[]}}]}}}' ;;
*) exit 1 ;;
esac
`

func TestTheDashboardReadsGitHubThroughOneHeartbeatOnTmux(t *testing.T) {
	requireTmux(t)
	bin := buildProveo(t)
	home, tools, dir := t.TempDir(), t.TempDir(), t.TempDir()
	origin, work, ghLog := filepath.Join(dir, "origin"), filepath.Join(dir, "work"), filepath.Join(dir, "gh.log")
	git := func(wd string, args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", wd, "-c", "user.email=t@e", "-c", "user.name=t"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git(dir, "init", "-q", "-b", "main", origin)
	writeFile(t, filepath.Join(origin, "base.txt"), []byte("base\n"))
	git(origin, "add", "-A")
	git(origin, "commit", "-qm", "base")
	git(dir, "clone", "-q", origin, work)
	git(work, "config", "remote.origin.gh-resolved", "acme/app")
	for name, body := range map[string]string{"gh": heartbeatGh, "sbx": reviewBaseSbx} {
		if err := os.WriteFile(filepath.Join(tools, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	sess := schedule.NewTmux("heartbeat", dashboardTmux(t))
	err := sess.Start(160, 40, "env", "TERM=xterm-256color", "COLORTERM=truecolor", "NO_COLOR=0", "PROVEO_HOME="+home,
		"PROVEO_STATE_ROOT="+home, "PROVEO_SBX_STORAGE="+home, "GH_LOG="+ghLog, "LINEAR_API_KEY=",
		"PATH="+tools+string(os.PathListSeparator)+os.Getenv("PATH"), "sh", "-c", `cd "$1" && exec "$2"`, "sh", work, bin)
	if err != nil {
		t.Fatal(err)
	}
	frame := waitDashboardPane(t, sess, "Approved by @kai")
	if !strings.Contains(frame, "Changes requested by @lee") {
		t.Fatalf("each review request names who approved it or asked for changes:\n%s", frame)
	}
	time.Sleep(3 * time.Second)
	log, err := os.ReadFile(ghLog)
	if err != nil {
		t.Fatal(err)
	}
	calls := strings.Split(strings.TrimSpace(string(log)), "\n")
	for _, c := range calls {
		if c != "api graphql --input -" {
			t.Errorf("gh %s; every read rides the heartbeat's one GraphQL request", c)
		}
	}
	if len(calls) != 1 {
		t.Errorf("gh ran %d times in the first seconds; the heartbeat beats once a minute:\n%s", len(calls), log)
	}
}
