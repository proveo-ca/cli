// SPEC: _spec/_paradigms/dashboard-terminal-design.puml (RESERVED DISK)
package dashboard

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestTheDiskMeterHatchesWhatSandboxesReserved(t *testing.T) {
	const g = uint64(1 << 30)
	for _, tc := range []struct {
		name                  string
		used, reserved, total uint64
		want                  string
	}{
		{"reserves fill the free cells", 740 * g, 192 * g, 926 * g, "▮▮▮▮▮▮▮▮▮▮▮▮▨▨▨"},
		{"a reserve is capped at the free cells", 896 * g, 192 * g, 926 * g, "▮▮▮▮▮▮▮▮▮▮▮▮▮▮▨"},
		{"no reserve, no hatch", 740 * g, 0, 926 * g, "▮▮▮▮▮▮▮▮▮▮▮▮▯▯▯"},
		{"one sandbox hatches one cell", 400 * g, 32 * g, 926 * g, "▮▮▮▮▮▮▮▨▯▯▯▯▯▯▯"},
	} {
		if got := ansi.Strip(diskMeter(tc.used, tc.reserved, tc.total, 64*g)); got != tc.want {
			t.Errorf("%s: meter = %s; want %s", tc.name, got, tc.want)
		}
	}
}

func TestTheCapacityRowNamesTheReservedDisk(t *testing.T) {
	const g = uint64(1 << 30)
	m := &dashModel{}
	m.data.Capacity.Disk, m.data.Capacity.DiskFree, m.data.Reserved = 926*g, 186*g, 192*g
	if got := ansi.Strip(m.capacity(200)); !strings.Contains(got, "740 / 926 GiB, 192 reserved") || !strings.Contains(got, "▨") {
		t.Errorf("capacity row = %q; want the hatched cells and the reserved total", got)
	}
	m.data.Reserved = 0
	if got := ansi.Strip(m.capacity(200)); strings.Contains(got, "reserved") {
		t.Errorf("capacity row = %q; nothing reserved names no reserve", got)
	}
}
