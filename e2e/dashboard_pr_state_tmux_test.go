//go:build e2e && !windows

// SPEC: _spec/internal/dashboard/provider-heartbeat.puml
package e2e

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/proveo-ca/proveo/internal/schedule"
)

// mergedPRGh answers every beat with no review requests and, for the review run's PR, a merged and approved #12.
const mergedPRGh = `#!/bin/sh
case "$1 $2" in
"api graphql")
  cat >/dev/null
  printf '%s\n' '{"data":{"rateLimit":{"limit":5000,"remaining":4990,"resetAt":"2030-01-01T00:00:00Z"},"q0":{"nodes":[]},"r0":{"a0":{"nodes":[]},"a1":{"nodes":[]},"a2":
{"number":12,"url":"https://github.com/acme/app/pull/12","title":"Snowflake incremental","author":{"login":"ana"},"headRefName":"feature","baseRefName":"main","body":"","state":"MERGED","files":{"nodes":[{"path":"feature.go"}]},"additions":1,"deletions":0,"createdAt":"2026-12-01T00:00:00Z","isDraft":false,"mergeable":"UNKNOWN","reviewDecision":"APPROVED","latestReviews":{"nodes":[]},"latestOpinionatedReviews":{"nodes":[{"state":"APPROVED","author":{"login":"kai"}}]},"commits":{"nodes":[]},"reviewThreads":{"nodes":[]}}}}}' ;;
*) exit 1 ;;
esac
`

func TestACardShowsItsPRMergedOnTmux(t *testing.T) {
	requireTmux(t)
	bin := buildProveo(t)
	home, tools, dir := t.TempDir(), t.TempDir(), t.TempDir()
	origin, work := filepath.Join(dir, "origin"), filepath.Join(dir, "work")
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
	for name, body := range map[string]string{"gh": mergedPRGh, "sbx": reviewBaseSbx} {
		if err := os.WriteFile(filepath.Join(tools, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	name, _, err := schedule.NewReviewJob(home, work, "claudecode", "https://github.com/acme/app/pull/12", "Review #12: Snowflake incremental", "Review it.", "")
	if err != nil {
		t.Fatal(err)
	}
	finished := time.Now().Add(-time.Hour)
	result, _ := json.Marshal(schedule.Result{Job: name, Entry: "dashboard", Started: finished.Add(-10 * time.Minute), Finished: finished, Outcome: "done"})
	if err := os.MkdirAll(schedule.LogDir(home, name), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(schedule.LogDir(home, name), finished.Format("20060102-150405")+".json"), result)

	sess := schedule.NewTmux("prstate", dashboardTmux(t))
	err = sess.Start(160, 40, "env", "TERM=xterm-256color", "COLORTERM=truecolor", "NO_COLOR=0", "PROVEO_HOME="+home,
		"PROVEO_STATE_ROOT="+home, "PROVEO_SBX_STORAGE="+home, "LINEAR_API_KEY=",
		"PATH="+tools+string(os.PathListSeparator)+os.Getenv("PATH"), "sh", "-c", `cd "$1" && exec "$2"`, "sh", work, bin)
	if err != nil {
		t.Fatal(err)
	}
	frame := waitDashboardPane(t, sess, "#12 merged")
	if !strings.Contains(frame, " Merged ") || strings.Contains(frame, "Approved") {
		t.Fatalf("a merged PR's card says Merged on its edge, not the approval that preceded the merge:\n%s", frame)
	}
}
