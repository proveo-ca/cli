// SPEC: _spec/internal/dashboard/workspace-instances.puml (BLANK INSTANCE NAME)
package sandbox

import "testing"

func TestABlankTaskNamesTheSandboxAdhocNotTheHarnessTwice(t *testing.T) {
	for _, tc := range []struct{ agent, task, want string }{
		{"claudecode", "", "claudecode-adhoc-ede6153d5f"},
		{"claudecode", "CONN-24: Plaid connector", "claudecode-conn-24-pl-ede6153d5f"},
		{"codex", "  ", "codex-adhoc-ede6153d5f"},
	} {
		if got := taskSandboxName(tc.agent, tc.task, "ede6153d5f"); got != tc.want {
			t.Errorf("taskSandboxName(%q, %q) = %q; want %q", tc.agent, tc.task, got, tc.want)
		}
	}
}
