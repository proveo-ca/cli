// SPEC: _spec/internal/sbx/kept-sandbox-ports.puml
package run

import (
	"testing"

	"github.com/proveo-ca/proveo/internal/devports"
)

// A kept sandbox's recorded host port is free on the host while it is stopped, yet sbx binds it
// again at its next start; a new run takes the next free host port instead.
func TestANewRunSkipsAHostPortAKeptSandboxRecorded(t *testing.T) {
	prevReserved, prevFree := reservedHostPorts, loopbackFree
	t.Cleanup(func() { reservedHostPorts, loopbackFree = prevReserved, prevFree })
	loopbackFree = func(int) bool { return true }
	first, _ := devports.HostPortFor(8083, func(int) bool { return true })
	var asked string
	reservedHostPorts = func(own string) []int { asked = own; return []int{first} }

	kept, unpublished := planPorts([]devports.Candidate{{Port: 8083, Tool: "vite", Source: "package.json"}}, t.TempDir(), false, "claudecode-conn-91")
	if len(kept) != 1 || len(unpublished) != 0 {
		t.Fatalf("kept %+v, unpublished %+v; want the port published", kept, unpublished)
	}
	next, _ := devports.HostPortFor(8083, func(h int) bool { return h != first })
	if kept[0].Host != next || kept[0].Host == first {
		t.Errorf("host port = %d, want %d: %d belongs to a kept sandbox", kept[0].Host, next, first)
	}
	if asked != "claudecode-conn-91" {
		t.Errorf("reserved ports asked for %q; the sandbox this run resumes keeps its own port", asked)
	}

	reservedHostPorts = func(string) []int { t.Error("--print asked sbx for reserved ports"); return nil }
	if kept, _ := planPorts([]devports.Candidate{{Port: 8083}}, t.TempDir(), true, ""); len(kept) != 1 || kept[0].Host != first {
		t.Errorf("--print plan = %+v, want the first host port without asking sbx", kept)
	}
}
