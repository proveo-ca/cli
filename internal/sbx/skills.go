// SPEC: _spec/internal/sbx/agent-skills.puml
package sbx

import "encoding/json"

var skillsJSON = func() ([]byte, error) { return bounded(Binary, "skills", "ls", "--json") }

// SkillsStore is the names in sbx's shared skills store; ok is false when sbx cannot list it.
func SkillsStore() (names []string, ok bool) {
	out, err := skillsJSON()
	if err != nil {
		return nil, false
	}
	var ls struct {
		Store  string   `json:"store"`
		Skills []string `json:"skills"`
	}
	if json.Unmarshal(out, &ls) != nil || ls.Store == "" {
		return nil, false
	}
	return ls.Skills, true
}
