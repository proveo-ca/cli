// SPEC: _spec/internal/vals/best-models.puml
package vals

import (
	"strings"
	"testing"
)

func snapshotFeed(t *testing.T) Feed {
	t.Helper()
	f, err := Parse(Snapshot())
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestTheSnapshotHoldsBothCurrentBoards(t *testing.T) {
	f := snapshotFeed(t)
	tb, ok := f.Current(TerminalBench)
	if !ok || tb.Name != "Terminal-Bench 4.0" || tb.Archived || tb.Updated != "2026-11-19" || len(tb.Top) != 10 {
		t.Errorf("terminal-bench = %+v, %v; want the current 4.0 board, not 2.1 or Science", tb, ok)
	}
	vi, ok := f.Current(ValsIndex)
	if !ok || vi.Page != "https://www.vals.ai/benchmarks/vals_index" || vi.Archived || vi.Updated != "2026-11-25" {
		t.Errorf("vals index = %+v, %v; want the one board of six that is not archived", vi, ok)
	}
	if err := f.Complete(); err != nil {
		t.Errorf("the snapshot is incomplete: %v", err)
	}
}

func TestAnEntryReadsItsVendorIDAndScore(t *testing.T) {
	f, err := Parse([]byte(strings.Join([]string{
		"## Terminal-Bench 9.0", "", "- Page: https://www.vals.ai/benchmarks/terminal-bench-9", "- Category: Coding",
		"- Updated: 2027-01-02", "- Models evaluated: 3", "", "Top 3 by Score:", "",
		"1. [Kimi K9 (Mini-SWE-agent)](https://www.vals.ai/models/kimi_kimi-k9-pro): 70.50%",
		"2. [Grok 9](https://www.vals.ai/models/grok_grok-9): 0.612",
		"3. [Mistral L9](https://www.vals.ai/models/mistralai_mistral-large-9): 50%",
	}, "\n")))
	if err != nil {
		t.Fatal(err)
	}
	tb, ok := f.Current(TerminalBench)
	if !ok || len(tb.Top) != 3 {
		t.Fatalf("board = %+v, %v", tb, ok)
	}
	want := []Entry{
		{Rank: 1, Name: "Kimi K9 (Mini-SWE-agent)", Vendor: "kimi", ID: "kimi-k9-pro", Score: 70.5},
		{Rank: 2, Name: "Grok 9", Vendor: "grok", ID: "grok-9", Score: 0.612},
		{Rank: 3, Name: "Mistral L9", Vendor: "mistralai", ID: "mistral-large-9", Score: 50},
	}
	for i, w := range want {
		if tb.Top[i] != w {
			t.Errorf("entry %d = %+v; want %+v", i, tb.Top[i], w)
		}
	}
	for vendor, want := range map[string]string{"kimi": "moonshot", "grok": "xai", "mistralai": "mistral", "anthropic": "anthropic", "meta": ""} {
		if got := Provider(vendor); got != want {
			t.Errorf("Provider(%q) = %q; want %q", vendor, got, want)
		}
	}
}

func TestTextWithoutBoardsIsRefused(t *testing.T) {
	if _, err := Parse([]byte("<html>moved</html>")); err == nil {
		t.Error("a page with no board parsed")
	}
	f, err := Parse([]byte("## Vals Index\n- Page: x\n- Category: Index\n- Updated: 2026-11-25\nTop 1 by Accuracy:\n1. [A](https://www.vals.ai/models/anthropic_a): 1%\n"))
	if err != nil {
		t.Fatal(err)
	}
	if f.Complete() == nil {
		t.Error("a feed without a Terminal-Bench board counts as complete")
	}
}

func TestEachHarnessGetsItsProvidersBestPerBoard(t *testing.T) {
	f := snapshotFeed(t)
	for _, tc := range []struct {
		target   string
		detected []string
		want     []string // flag value per board: Terminal-Bench, then Vals Index
	}{
		{"claudecode", nil, []string{"claude-fable-5-2", "claude-fable-5-2"}},
		{"codex", nil, []string{"gpt-6.2-astra", "gpt-6.2-astra"}},
		{"opencode", []string{"google"}, []string{"google/gemini-4-carbon", "google/gemini-4-neon"}},
		{"opencode", []string{"moonshot", "openai"}, []string{"moonshotai/kimi-k3.1-pro", "openai/gpt-6.2-astra"}},
		{"hermes", []string{"anthropic"}, nil},
		{"cursor", []string{"anthropic"}, nil},
	} {
		var got []string
		for _, p := range Picks(f, tc.target, tc.detected) {
			got = append(got, p.Flag)
		}
		if strings.Join(got, " ") != strings.Join(tc.want, " ") {
			t.Errorf("%s %v picks = %v; want %v", tc.target, tc.detected, got, tc.want)
		}
	}
}

func TestAPickNamesItsBoardRankAndScore(t *testing.T) {
	picks := Picks(snapshotFeed(t), "claudecode", nil)
	if len(picks) != 2 {
		t.Fatalf("picks = %+v", picks)
	}
	tb := picks[0]
	if tb.Board != "Terminal-Bench 4.0" || tb.Rank != 1 || tb.Score != 65.15 || tb.Updated != "2026-11-19" || tb.Provider != "anthropic" {
		t.Errorf("terminal-bench pick = %+v; the tie with Opus 5.5 keeps the feed's order", tb)
	}
	if got := tb.Badge(); got != "Terminal-Bench 4.0 #1" {
		t.Errorf("badge = %q", got)
	}
}

func TestAReviewTakesTerminalBenchThenTheValsIndex(t *testing.T) {
	f := snapshotFeed(t)
	if p, ok := ReviewPick(f, "claudecode", nil); !ok || p.Flag != "claude-fable-5-2" || p.Board != "Terminal-Bench 4.0" {
		t.Errorf("claudecode review = %+v, %v", p, ok)
	}
	only, err := Parse([]byte(strings.Join([]string{
		"## Terminal-Bench 4.0", "- Category: Coding", "- Updated: 2026-11-19", "Top 1 by Score:",
		"1. [Claude Fable 5.2](https://www.vals.ai/models/anthropic_claude-fable-5-2): 65.15%",
		"## Vals Index", "- Category: Index", "- Updated: 2026-11-25", "Top 2 by Accuracy:",
		"1. [Claude Fable 5.2](https://www.vals.ai/models/anthropic_claude-fable-5-2): 70.06%",
		"2. [GPT-6.2 Astra](https://www.vals.ai/models/openai_gpt-6.2-astra): 66.36%",
	}, "\n")))
	if err != nil {
		t.Fatal(err)
	}
	if p, ok := ReviewPick(only, "codex", nil); !ok || p.Flag != "gpt-6.2-astra" || p.Board != "Vals Index" {
		t.Errorf("codex review = %+v, %v; openai is outside Terminal-Bench's top, so the Vals Index decides", p, ok)
	}
	if p, ok := ReviewPick(only, "hermes", nil); ok {
		t.Errorf("hermes review = %+v; hermes has no remote-model path", p)
	}
}
