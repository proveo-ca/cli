// SPEC: _spec/internal/sbx/agent-skills.puml
package sandbox

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/proveo-ca/proveo/internal/guestbrowser"
	"github.com/proveo-ca/proveo/internal/manifest"
	"github.com/proveo-ca/proveo/internal/sbx"
)

func TestAHarnessWithASkillsDirTakesTheSbxStoreBesideIt(t *testing.T) {
	in := Input{Target: "claudecode", Image: "example", Lookup: func(string) string { return "" }}
	in.Man.Capabilities.SkillsDir = ".claude/skills"
	cfg, kit, _ := Spec(in)
	skills := kit.capabilities(sbx.CapAgentSkills)
	if len(skills) != 1 || !skills[0].Optional {
		t.Fatalf("agent-skills@1 = %+v, want one optional entry", skills)
	}
	var got sbx.AgentSkillsV3
	if err := decode(skills[0].Config, &got); err != nil {
		t.Fatal(err)
	}
	if want := (sbx.AgentSkillsV3{Path: SharedSkillsPath, Mode: sbx.SkillsReadOnly}); got != want {
		t.Errorf("agent-skills@1 config = %+v, want %+v: the store mounts beside ~/.claude/skills, never over it (sbx#849)", got, want)
	}
	if got := envValue(cfg.Env, SharedSkillsEnv); got != SharedSkillsPath+"|.claude/skills" {
		t.Errorf("%s = %q, want the store path and the skills dir", SharedSkillsEnv, got)
	}
	seeds := 0
	for _, h := range kit.Hooks() {
		if !slices.Contains(h.Env, guestbrowser.ModeEnv) {
			continue
		}
		seeds++
		if !slices.Contains(h.Env, SharedSkillsEnv) {
			t.Errorf("proveo hook %q does not pass %s to the seed", h.Description, SharedSkillsEnv)
		}
	}
	if seeds == 0 {
		t.Error("no proveo hook found; the seed cannot read the store path")
	}
}

// The notice names what `sbx skills import` would add: top-level dirs of its host dirs, in its order, links followed.
func TestTheRunNamesHostSkillsTheSbxStoreLacks(t *testing.T) {
	home := t.TempDir()
	for _, rel := range []string{".agents/skills/review-demo", ".claude/skills/cloudflare", ".claude/skills/review-demo",
		".cursor/skills/cursor-only", ".claude/skills/.hidden", "elsewhere/linked"} {
		if err := os.MkdirAll(filepath.Join(home, filepath.FromSlash(rel)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(home, ".claude", "skills", "README.md"), []byte("not a skill"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(home, "elsewhere", "linked"), filepath.Join(home, ".claude", "skills", "linked")); err != nil {
		t.Fatal(err)
	}
	if got, want := missingHostSkills(home, []string{"cloudflare"}), []string{"review-demo", "linked", "cursor-only"}; !slices.Equal(got, want) {
		t.Errorf("missing = %v, want %v", got, want)
	}

	prev := skillsStore
	t.Cleanup(func() { skillsStore = prev })
	man := manifest.Manifest{Name: "claudecode"}
	man.Capabilities.SkillsDir = ".claude/skills"
	skillsStore = func() ([]string, bool) { return []string{"cloudflare"}, true }
	items := MissingSkillsItems(man, home)
	if len(items) != 1 || !items[0].Warn || items[0].Text != "host skills — 3 not in sbx's skills store" ||
		!slices.Contains(items[0].Detail, "review-demo, linked, cursor-only") ||
		!strings.Contains(strings.Join(items[0].Detail, "\n"), "sbx skills import") {
		t.Errorf("notice = %+v", items)
	}
	skillsStore = func() ([]string, bool) { return []string{"cloudflare", "review-demo", "linked", "cursor-only"}, true }
	if got := MissingSkillsItems(man, home); got != nil {
		t.Errorf("a store holding every host skill still warns: %+v", got)
	}
	skillsStore = func() ([]string, bool) { return nil, false }
	if got := MissingSkillsItems(man, home); got != nil {
		t.Errorf("an sbx that cannot list its store warns: %+v", got)
	}
	skillsStore = func() ([]string, bool) { t.Error("a harness with no skills dir asked sbx"); return nil, false }
	if got := MissingSkillsItems(manifest.Manifest{Name: "cursor"}, home); got != nil {
		t.Errorf("a harness with no skills dir warns: %+v", got)
	}
}

func TestTheMissingSkillsNoticeShowsFiveNamesAndACount(t *testing.T) {
	home := t.TempDir()
	for i := range 7 {
		if err := os.MkdirAll(filepath.Join(home, ".claude", "skills", fmt.Sprintf("s%d", i)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	prev := skillsStore
	t.Cleanup(func() { skillsStore = prev })
	skillsStore = func() ([]string, bool) { return nil, true }
	man := manifest.Manifest{Name: "claudecode"}
	man.Capabilities.SkillsDir = ".claude/skills"
	items := MissingSkillsItems(man, home)
	if len(items) != 1 || items[0].Detail[0] != "s0, s1, s2, s3, s4 … and 2 more" {
		t.Errorf("notice = %+v", items)
	}
}

func TestAHarnessWithoutASkillsDirTakesNoSbxStore(t *testing.T) {
	in := Input{Target: "cursor", Image: "example", Lookup: func(string) string { return "" }}
	cfg, kit, _ := Spec(in)
	if got := kit.capabilities(sbx.CapAgentSkills); len(got) != 0 {
		t.Errorf("agent-skills@1 = %+v, want none", got)
	}
	if got := envValue(cfg.Env, SharedSkillsEnv); got != "" {
		t.Errorf("%s = %q, want unset", SharedSkillsEnv, got)
	}
}
