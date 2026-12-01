//go:build e2e

// SPEC: _spec/internal/sbx/agent-skills.puml
package e2e

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/proveo-ca/proveo/internal/sbx"
)

// writeNested is writeFile after creating path's parent dirs.
func writeNested(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, path, data)
}

// sbxSkillsStore is the host dir `sbx skills ls` reads.
func sbxSkillsStore(t *testing.T) string {
	t.Helper()
	out, err := exec.Command(sbx.Binary, "skills", "ls", "--json").Output()
	if err != nil {
		t.Skipf("sbx skills unavailable: %v", err)
	}
	var ls struct {
		Store string `json:"store"`
	}
	if err := json.Unmarshal(out, &ls); err != nil || ls.Store == "" {
		t.Fatalf("sbx skills ls --json: %v\n%s", err, out)
	}
	return ls.Store
}

// TestHostSkillsReachTheClaudeCodeSandbox puts a skill in sbx's store, the way
// `sbx skills import` copies a host one, and checks the agent reads it beside a
// proveo-home skill in a ~/.claude/skills that stays writable.
func TestHostSkillsReachTheClaudeCodeSandbox(t *testing.T) {
	requireHarness(t, "claudecode")
	store := sbxSkillsStore(t)
	name := fmt.Sprintf("proveo-e2e-%d", time.Now().UnixNano())
	marker := "store skill " + name
	t.Cleanup(func() { _ = exec.Command(sbx.Binary, "skills", "rm", "--force", name).Run() })
	writeNested(t, filepath.Join(store, name, "SKILL.md"),
		[]byte("---\nname: "+name+"\ndescription: proveo e2e fixture\n---\n\n"+marker+"\n"))

	home, work := t.TempDir(), t.TempDir()
	writeNested(t, filepath.Join(home, ".claude", "skills", "proveo-e2e-home", "SKILL.md"), []byte("home skill\n"))
	writeFile(t, filepath.Join(work, "README.md"), []byte("# skills\n"))
	gitInit(t, work)
	k := launchKit(t, buildProveo(t), "claudecode", work, []string{"PROVEO_HOME=" + home})

	skills := "$HOME/.claude/skills"
	if out, rc := k.raw("readlink "+skills+"/"+name, time.Minute); rc != 0 || strings.TrimSpace(out) != "/opt/proveo/sbx-skills/"+name {
		t.Errorf("~/.claude/skills/%s = %q (rc %d), want a link into the sbx store", name, out, rc)
	}
	if out, rc := k.raw("cat "+skills+"/"+name+"/SKILL.md", time.Minute); rc != 0 || !strings.Contains(out, marker) {
		t.Errorf("the agent cannot read the store skill (rc %d):\n%s", rc, out)
	}
	if out, rc := k.raw("cat "+skills+"/proveo-e2e-home/SKILL.md", time.Minute); rc != 0 || !strings.Contains(out, "home skill") {
		t.Errorf("the proveo-home skill is gone beside the store (rc %d):\n%s", rc, out)
	}
	if out, rc := k.raw("touch "+skills+"/.proveo-e2e-write && rm "+skills+"/.proveo-e2e-write", time.Minute); rc != 0 {
		t.Errorf("~/.claude/skills is not writable (sbx#849 mounts the store over it):\n%s", out)
	}
	if _, ok := k.end(); !ok {
		t.Fatal("run did not exit")
	}
	if _, err := os.Lstat(filepath.Join(home, ".claude", "skills", name)); err == nil {
		t.Errorf("teardown carried the store skill %s into the proveo home", name)
	}
}
