// SPEC: _spec/internal/sbx/agent-skills.puml
package contract_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/proveo-ca/proveo/internal/testx"
)

// runSkillsSeed sources the lib, links the sbx store, then runs one direction of the config sync.
func runSkillsSeed(t *testing.T, bash string, env map[string]string, mode string) string {
	t.Helper()
	script := `set -euo pipefail
source "$1/packages/lib/entrypoint-lib.sh"
[[ -z "${PROVEO_TEST_UNSET_SBX_SKILLS:-}" ]] || unset PROVEO_SBX_SKILLS
proveo_link_sbx_skills
proveo_sync_config ` + mode + `
echo "rc=$?"`
	cmd := exec.Command(bash, "-c", script, "bash", repoRoot(t))
	cmd.Env = append(os.Environ(),
		"PROVEO_HOME=", "PROVEO_STATE_HOME=", "PROVEO_CONFIG_DIRS=", "PROVEO_CONFIG_SYNC=", "PROVEO_STATE_DIRS=", "PROVEO_SBX_SKILLS=")
	for k, v := range env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "rc=0") {
		t.Fatalf("link + config %s failed: %v\n%s", mode, err, out)
	}
	return string(out)
}

func readOrEmpty(path string) string {
	b, _ := os.ReadFile(path)
	return string(b)
}

// The store is the operator's host skills (sbx skills import): it wins a name
// clash with the proveo home's copy, never reaches the proveo home, and leaves
// Claude Code's own synced/ alone.
func TestSbxStoreSkillsAreLinkedAndWinANameClash(t *testing.T) {
	t.Parallel()
	if testx.InLinux(t) {
		return
	}
	bash := bashOrSkip(t)
	store, agent, state := t.TempDir(), t.TempDir(), t.TempDir()
	env := map[string]string{
		"HOME": agent, "PROVEO_STATE_HOME": state, "PROVEO_CONFIG_DIRS": ".claude|.claude|",
		"PROVEO_SBX_SKILLS": store + "|.claude/skills",
	}
	skills := filepath.Join(agent, ".claude", "skills")
	seedFile(t, filepath.Join(store, "review-demo", "SKILL.md"), "# review-demo from the store\n")
	seedFile(t, filepath.Join(store, "cloudflare", "SKILL.md"), "# cloudflare from the store\n")
	seedFile(t, filepath.Join(store, "synced", "x", "SKILL.md"), "# a host's claude.ai sync\n")
	seedFile(t, filepath.Join(state, ".claude", "skills", "cloudflare", "SKILL.md"), "# stale proveo copy\n")
	seedFile(t, filepath.Join(state, ".claude", "skills", "review-pr", "SKILL.md"), "# review-pr\n")
	seedFile(t, filepath.Join(state, ".claude", "skills", "synced", "old", "SKILL.md"), "# this sandbox's claude.ai sync\n")
	seedFile(t, filepath.Join(skills, "cloudflare", "SKILL.md"), "# an earlier run's VM copy\n")

	out := runSkillsSeed(t, bash, env, "restore")
	if !strings.Contains(out, "2 from the sbx store linked into ~/.claude/skills") {
		t.Errorf("the seed did not report the linked store entries:\n%s", out)
	}
	for _, name := range []string{"review-demo", "cloudflare"} {
		if got, err := os.Readlink(filepath.Join(skills, name)); err != nil || got != filepath.Join(store, name) {
			t.Errorf("%s = link %q (%v), want a link into the store", name, got, err)
		}
	}
	if got := readOrEmpty(filepath.Join(skills, "cloudflare", "SKILL.md")); !strings.Contains(got, "from the store") {
		t.Errorf("cloudflare reads %q; the store must win a name clash", got)
	}
	if fi, err := os.Lstat(filepath.Join(skills, "review-pr")); err != nil || !fi.IsDir() {
		t.Errorf("review-pr, only in the proveo home, was not restored as a dir: %v", err)
	}
	if fi, err := os.Lstat(filepath.Join(skills, "synced")); err != nil || !fi.IsDir() {
		t.Errorf("synced is not a plain dir (%v): Claude Code writes its claude.ai skills there", err)
	}
	if got := readOrEmpty(filepath.Join(skills, "synced", "old", "SKILL.md")); got == "" {
		t.Error("synced lost this sandbox's own claude.ai skills")
	}

	seedFile(t, filepath.Join(skills, "review-pr", "notes.md"), "kept\n")
	runSkillsSeed(t, bash, env, "save")
	if got := readOrEmpty(filepath.Join(state, ".claude", "skills", "cloudflare", "SKILL.md")); !strings.Contains(got, "stale proveo copy") {
		t.Errorf("save rewrote the proveo home's cloudflare with %q; store entries must not reach it", got)
	}
	if _, err := os.Lstat(filepath.Join(state, ".claude", "skills", "review-demo")); err == nil {
		t.Error("save carried the store-only review-demo into the proveo home")
	}
	if readOrEmpty(filepath.Join(state, ".claude", "skills", "review-pr", "notes.md")) != "kept\n" {
		t.Error("save dropped an edit to a proveo-home skill")
	}

	if err := os.RemoveAll(filepath.Join(store, "review-demo")); err != nil {
		t.Fatal(err)
	}
	runSkillsSeed(t, bash, env, "restore")
	if _, err := os.Lstat(filepath.Join(skills, "review-demo")); err == nil {
		t.Error("a skill removed from the store left its link behind")
	}
}

// Every harness but claudecode seeds with PROVEO_SBX_SKILLS unset, under set -u.
func TestTheSkillsSeedIsANoOpWithoutTheVariable(t *testing.T) {
	t.Parallel()
	if testx.InLinux(t) {
		return
	}
	bash := bashOrSkip(t)
	agent, state := t.TempDir(), t.TempDir()
	seedFile(t, filepath.Join(state, ".claude", "skills", "review-pr", "SKILL.md"), "# review-pr\n")
	out := runSkillsSeed(t, bash, map[string]string{
		"HOME": agent, "PROVEO_STATE_HOME": state, "PROVEO_CONFIG_DIRS": ".claude|.claude|",
		"PROVEO_TEST_UNSET_SBX_SKILLS": "1",
	}, "restore")
	if strings.Contains(out, "sbx store linked") {
		t.Errorf("the seed linked a store it was never given:\n%s", out)
	}
	if got := readOrEmpty(filepath.Join(agent, ".claude", "skills", "review-pr", "SKILL.md")); got != "# review-pr\n" {
		t.Errorf("review-pr reads %q; the config restore must run as before", got)
	}
}

// With the store off (sbx --skills=off, or the host setting), the seed drops
// its links and the proveo home's copies come back.
func TestAnAbsentSbxStoreRestoresTheProveoHomeCopies(t *testing.T) {
	t.Parallel()
	if testx.InLinux(t) {
		return
	}
	bash := bashOrSkip(t)
	store, agent, state := filepath.Join(t.TempDir(), "absent"), t.TempDir(), t.TempDir()
	skills := filepath.Join(agent, ".claude", "skills")
	seedFile(t, filepath.Join(state, ".claude", "skills", "cloudflare", "SKILL.md"), "# proveo copy\n")
	if err := os.MkdirAll(skills, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(store, "cloudflare"), filepath.Join(skills, "cloudflare")); err != nil {
		t.Fatal(err)
	}
	runSkillsSeed(t, bash, map[string]string{
		"HOME": agent, "PROVEO_STATE_HOME": state, "PROVEO_CONFIG_DIRS": ".claude|.claude|",
		"PROVEO_SBX_SKILLS": store + "|.claude/skills",
	}, "restore")
	if got := readOrEmpty(filepath.Join(skills, "cloudflare", "SKILL.md")); got != "# proveo copy\n" {
		t.Errorf("cloudflare reads %q, want the proveo home's copy once the store is gone", got)
	}
}
