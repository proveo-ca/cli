// SPEC: _spec/internal/dashboard/review-reports.puml
package dashboard

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/proveo-ca/proveo/internal/ui"
)

const changeTree = `@startwbs
!include common.iuml
<style>
wbsDiagram { node { Padding 4 } }
</style>
' a review-map change tree
* internal/dashboard
**[#d9f2e4] report_folder.go
**[#FCEFD4] report.go
** diagrams
***[#d9f2e4] ~_~_tests~_~_
***[#f7dcdc] old.go
** :multi
line;
**_[#dfe6f7] moved.go <<renamed>>
legend right
  A added
endlegend
@endwbs
`

func TestParseWBSReadsDepthsLabelsAndReviewMapColours(t *testing.T) {
	t.Parallel()
	got := parseWBS(changeTree)
	want := []wbsNode{
		{1, "internal/dashboard", 0},
		{2, "report_folder.go", 'A'},
		{2, "report.go", 'M'},
		{2, "diagrams", 0},
		{3, "__tests__", 'A'},
		{3, "old.go", 'D'},
		{2, "multi", 0},
		{2, "moved.go", 'R'},
	}
	if len(got) != len(want) {
		t.Fatalf("nodes = %+v, want %d", got, len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("node %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestDrawWBSDrawsEdgesAndStatusLetters(t *testing.T) {
	t.Parallel()
	rows := drawWBS(parseWBS(changeTree), ui.GlyphsSafe)
	var plain []string
	for _, r := range rows {
		plain = append(plain, strings.TrimRight(ansi.Strip(r), " "))
	}
	want := []string{
		"internal/dashboard",
		"├─ A report_folder.go",
		"├─ M report.go",
		"├─ diagrams",
		"│  ├─ A __tests__",
		"│  └─ D old.go",
		"├─ multi",
		"└─ R moved.go",
	}
	if strings.Join(plain, "\n") != strings.Join(want, "\n") {
		t.Errorf("tree:\n%s\nwant:\n%s", strings.Join(plain, "\n"), strings.Join(want, "\n"))
	}
	ascii := ansi.Strip(strings.Join(drawWBS(parseWBS(changeTree), ui.GlyphsASCII), "\n"))
	if strings.ContainsAny(ascii, "├└│") || !strings.Contains(ascii, "`- R moved.go") {
		t.Errorf("the ASCII tier draws plain edges:\n%s", ascii)
	}
}
