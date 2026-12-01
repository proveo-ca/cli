// SPEC: _spec/internal/sbx/agent-skills.puml
package sandbox

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/proveo-ca/proveo/internal/manifest"
	"github.com/proveo-ca/proveo/internal/sbx"
)

const (
	// SharedSkillsPath is where sbx mounts its skills store in the guest, beside the agent's own skills dir.
	SharedSkillsPath = "/opt/proveo/sbx-skills"
	// SharedSkillsEnv tells the seed the store path and the agent skills dir it links entries into.
	SharedSkillsEnv = "PROVEO_SBX_SKILLS"
)

// sharedSkills is the agent-skills@1 capability and the seed's env for a harness that declares a skills dir.
func sharedSkills(dir string) (sbx.CapabilityV3, string, bool) {
	if dir == "" {
		return sbx.CapabilityV3{}, "", false
	}
	return sbx.CapabilityV3{Type: sbx.CapAgentSkills, Optional: true,
			Config: sbx.AgentSkillsV3{Path: SharedSkillsPath, Mode: sbx.SkillsReadOnly}},
		SharedSkillsEnv + "=" + SharedSkillsPath + "|" + dir, true
}

// importDirs are the host dirs `sbx skills import` reads, in its order (`sbx skills import --help`, v0.54.0).
var importDirs = []string{".agents/skills", ".claude/skills", ".config/opencode/skills", ".copilot/skills", ".cursor/skills", ".factory/skills"}

var skillsStore = sbx.SkillsStore

// MissingSkillsItems warns about host skills `sbx skills import` would add to sbx's store, for a harness that reads the store.
func MissingSkillsItems(man manifest.Manifest, home string) []Item {
	if man.Capabilities.SkillsDir == "" || home == "" {
		return nil
	}
	stored, ok := skillsStore()
	if !ok {
		return nil
	}
	missing := missingHostSkills(home, stored)
	if len(missing) == 0 {
		return nil
	}
	shown, more := missing, ""
	if len(shown) > 5 {
		shown, more = shown[:5], fmt.Sprintf(" … and %d more", len(missing)-5)
	}
	return []Item{{Warn: true, Text: fmt.Sprintf("host skills — %d not in sbx's skills store", len(missing)),
		Detail: []string{strings.Join(shown, ", ") + more, "run `sbx skills import`; a sandbox links the store when it starts"}}}
}

// missingHostSkills is each top-level dir under home's import dirs, symlinks followed, whose name stored lacks.
func missingHostSkills(home string, stored []string) []string {
	have := map[string]bool{}
	for _, s := range stored {
		have[s] = true
	}
	var out []string
	for _, rel := range importDirs {
		dir := filepath.Join(home, filepath.FromSlash(rel))
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			name := e.Name()
			if strings.HasPrefix(name, ".") || have[name] {
				continue
			}
			if fi, err := os.Stat(filepath.Join(dir, name)); err != nil || !fi.IsDir() {
				continue
			}
			have[name] = true
			out = append(out, name)
		}
	}
	return out
}
