// SPEC: _spec/internal/sbx/agent-skills.puml
package sbx

import (
	"errors"
	"slices"
	"testing"
)

func TestSkillsStoreReadsSbxSkillsLs(t *testing.T) {
	prev := skillsJSON
	t.Cleanup(func() { skillsJSON = prev })
	for _, tt := range []struct {
		name  string
		out   string
		err   error
		names []string
		ok    bool
	}{
		{name: "listed", out: `{"store":"/s","skills":["a","b"]}`, names: []string{"a", "b"}, ok: true},
		{name: "empty store", out: `{"store":"/s","skills":[]}`, names: []string{}, ok: true},
		{name: "sbx without skills", err: errors.New("unknown command")},
		{name: "no store path", out: `{"skills":["a"]}`},
		{name: "garbage", out: `skills: a`},
	} {
		skillsJSON = func() ([]byte, error) { return []byte(tt.out), tt.err }
		names, ok := SkillsStore()
		if ok != tt.ok || !slices.Equal(names, tt.names) {
			t.Errorf("%s: SkillsStore() = %v, %v; want %v, %v", tt.name, names, ok, tt.names, tt.ok)
		}
	}
}
