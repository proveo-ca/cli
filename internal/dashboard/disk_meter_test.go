// SPEC: _spec/_paradigms/dashboard-terminal-design.puml (RESERVED DISK)
package dashboard

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestTheDiskMeterShowsWhatSandboxesReservedInMutedCells(t *testing.T) {
	const g = uint64(1 << 30)
	for _, tc := range []struct {
		name                  string
		used, reserved, total uint64
		fill, held, free      int
	}{
		{"reserves fill the free cells", 740 * g, 192 * g, 926 * g, 12, 3, 0},
		{"a reserve is capped at the free cells", 896 * g, 192 * g, 926 * g, 14, 1, 0},
		{"no reserve, no muted cell", 740 * g, 0, 926 * g, 12, 0, 3},
		{"one sandbox holds one cell", 400 * g, 32 * g, 926 * g, 7, 1, 7},
	} {
		got := diskMeter(tc.used, tc.reserved, tc.total, 64*g)
		if want := strings.Repeat("▮", tc.fill+tc.held) + strings.Repeat("▯", tc.free); ansi.Strip(got) != want {
			t.Errorf("%s: meter = %s; want %s, the reserve drawn as the used cells' ▮", tc.name, ansi.Strip(got), want)
		}
		if !strings.Contains(got, brand.Render(strings.Repeat("▮", tc.fill))) || strings.Contains(got, brand.Render(strings.Repeat("▮", tc.fill+1))) {
			t.Errorf("%s: want exactly %d brand cells:\n%q", tc.name, tc.fill, got)
		}
		if tc.held > 0 && !strings.Contains(got, muted.Render(strings.Repeat("▮", tc.held))) {
			t.Errorf("%s: want %d muted ▮ for the reserve:\n%q", tc.name, tc.held, got)
		}
	}
}

func TestTheCapacityRowNamesTheReservedDisk(t *testing.T) {
	const g = uint64(1 << 30)
	m := &dashModel{}
	m.data.Capacity.Disk, m.data.Capacity.DiskFree, m.data.Reserved = 926*g, 186*g, 192*g
	got := m.capacity(200)
	if !strings.Contains(ansi.Strip(got), "740 / 926 GiB, 192 reserved") || !strings.Contains(got, muted.Render("▮▮▮")) || strings.Contains(got, "▨") {
		t.Errorf("capacity row = %q; want muted ▮ for the reserve and the reserved total", got)
	}
	m.data.Reserved = 0
	if got := ansi.Strip(m.capacity(200)); strings.Contains(got, "reserved") {
		t.Errorf("capacity row = %q; nothing reserved names no reserve", got)
	}
}

func TestCapacityShowsVRAMBetweenRAMAndDisk(t *testing.T) {
	const g = uint64(1 << 30)
	m := &dashModel{}
	m.data.Capacity.Cores = 8
	m.data.Capacity.RAM = 32 * g
	m.data.Capacity.Disk = 128 * g
	m.data.Capacity.VRAM = 24 * g
	wide := ansi.Strip(m.capacity(200))
	if !strings.Contains(wide, "RAM — 32 GiB   VRAM ▮▮▮ 24 GiB   Disk") {
		t.Errorf("wide capacity row = %q", wide)
	}
	compact := ansi.Strip(m.capacity(80))
	if !strings.Contains(compact, "RAM 32 GiB   VRAM 24 GiB   Disk") {
		t.Errorf("compact capacity row = %q", compact)
	}
	m.data.Capacity.VRAM = 0
	if got := ansi.Strip(m.capacity(200)); strings.Contains(got, "VRAM") {
		t.Errorf("capacity row without discrete VRAM = %q", got)
	}
}
