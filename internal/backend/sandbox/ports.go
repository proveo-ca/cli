// SPEC: _spec/internal/sbx/kept-sandbox-ports.puml
package sandbox

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/proveo-ca/proveo/internal/sbx"
)

// hostPortFree is LoopbackFree; tests replace it.
var hostPortFree = LoopbackFree

// publishHost is the host port of a recorded -p spec, [[ip:]host:]guest[/proto]; ok is false without one.
func publishHost(spec string) (int, bool) {
	parts := strings.Split(strings.TrimSpace(spec), ":")
	if len(parts) < 2 {
		return 0, false
	}
	h, err := strconv.Atoi(parts[len(parts)-2])
	return h, err == nil && h > 0 && h < 65536
}

// ReservedHostPorts are the host ports other existing sandboxes recorded at creation: sbx binds them again when one starts.
func ReservedHostPorts(except string) []int {
	rows, err := listSandboxes()
	if err != nil {
		return nil
	}
	var out []int
	for _, row := range rows {
		if row.Name == except {
			continue
		}
		if r := readReceipt(row.Name); r != nil {
			for _, spec := range r.Publish {
				if h, ok := publishHost(spec); ok {
					out = append(out, h)
				}
			}
		}
	}
	return out
}

// unpublishHeld drops each mapping stopped sandbox name recorded whose host port is taken now, so sbx can start it.
func unpublishHeld(name string, report func(string, ...any)) error {
	r := readReceipt(name)
	if r == nil {
		return nil
	}
	kept := r.Publish[:0:0]
	defer func() {
		if len(kept) < len(r.Publish) {
			r.Publish = kept
			_ = writeReceipt(name, *r)
		}
	}()
	for i, spec := range r.Publish {
		h, ok := publishHost(spec)
		if !ok || hostPortFree(h) {
			kept = append(kept, spec)
			continue
		}
		report("sbx port unpublish %s %s — host port %d is in use", name, spec, h)
		if out, err := guestRun(sbx.UnpublishArgs(name, spec)...); err != nil {
			kept = append(kept, r.Publish[i:]...)
			return fmt.Errorf("unpublish %s from %s: %w: %s", spec, name, err, strings.TrimSpace(out))
		}
	}
	return nil
}
