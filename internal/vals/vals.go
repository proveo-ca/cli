// SPEC: _spec/internal/vals/best-models.puml
// Package vals reads Vals AI's public leaderboard feed and picks each harness's best model per board.
package vals

import (
	"bufio"
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

//go:embed llms-full.txt
var snapshot []byte

// Snapshot is the feed copy built into the binary.
func Snapshot() []byte { return snapshot }

// Board families a pick is ranked on.
const (
	TerminalBench = "Terminal-Bench"
	ValsIndex     = "Vals Index"
)

// Families is the order picks are offered and a review falls back in.
var Families = []string{TerminalBench, ValsIndex}

// Entry is one ranked model on a board.
type Entry struct {
	Rank   int
	Name   string
	Vendor string // the slug's prefix, e.g. "kimi"
	ID     string // the slug's model id, e.g. "kimi-k3.1-pro"
	Score  float64
}

// Board is one leaderboard section of the feed.
type Board struct {
	Name, Page, Category, Updated string
	Archived                      bool
	Top                           []Entry
}

// Feed is every board the text held, and where the text came from.
type Feed struct {
	Boards []Board
	Source string
}

var entryLine = regexp.MustCompile(`^(\d+)\. \[(.+)\]\(https://www\.vals\.ai/models/([A-Za-z0-9.:-]+)_([A-Za-z0-9_.:-]+)\): (-?[0-9.]+)%?$`)

var terminalBenchName = regexp.MustCompile(`^Terminal-Bench \d`)

// Parse reads the feed's boards; text with no board is an error.
func Parse(text []byte) (Feed, error) {
	var f Feed
	var b *Board
	sc := bufio.NewScanner(bytes.NewReader(text))
	sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if name, ok := strings.CutPrefix(line, "## "); ok {
			f.Boards = append(f.Boards, Board{Name: strings.TrimSpace(name)})
			b = &f.Boards[len(f.Boards)-1]
			continue
		}
		if b == nil {
			continue
		}
		switch {
		case strings.HasPrefix(line, "- Page: "):
			b.Page = strings.TrimSpace(strings.TrimPrefix(line, "- Page: "))
		case strings.HasPrefix(line, "- Category: "):
			cat := strings.TrimSpace(strings.TrimPrefix(line, "- Category: "))
			b.Category, _, b.Archived = strings.Cut(cat, " (archived")
		case strings.HasPrefix(line, "- Updated: "):
			b.Updated = strings.TrimSpace(strings.TrimPrefix(line, "- Updated: "))
		default:
			if m := entryLine.FindStringSubmatch(line); m != nil {
				rank, _ := strconv.Atoi(m[1])
				score, _ := strconv.ParseFloat(m[5], 64)
				b.Top = append(b.Top, Entry{Rank: rank, Name: m[2], Vendor: m[3], ID: m[4], Score: score})
			}
		}
	}
	if err := sc.Err(); err != nil {
		return Feed{}, err
	}
	if len(f.Boards) == 0 {
		return Feed{}, errors.New("no leaderboard in the feed")
	}
	return f, nil
}

// Current is the newest board of family that Vals still runs.
func (f Feed) Current(family string) (Board, bool) {
	var best Board
	found := false
	for _, b := range f.Boards {
		if b.Archived || len(b.Top) == 0 || !inFamily(b, family) {
			continue
		}
		if !found || b.Updated > best.Updated {
			best, found = b, true
		}
	}
	return best, found
}

func inFamily(b Board, family string) bool {
	switch family {
	case TerminalBench:
		return terminalBenchName.MatchString(b.Name) && b.Category == "Coding"
	default:
		return b.Name == family
	}
}

// Complete reports which board family the feed lacks; nil when it holds every one.
func (f Feed) Complete() error {
	for _, family := range Families {
		if _, ok := f.Current(family); !ok {
			return fmt.Errorf("no current %s board in the feed", family)
		}
	}
	return nil
}

// vendorProviders maps a Vals vendor to proveo's provider registry name.
var vendorProviders = map[string]string{
	"anthropic": "anthropic", "openai": "openai", "google": "google", "kimi": "moonshot", "grok": "xai",
	"mistralai": "mistral", "deepseek": "deepseek", "zai": "zai", "minimax": "minimax",
}

// Provider is the registry name a Vals vendor maps to; "" for none.
func Provider(vendor string) string { return vendorProviders[vendor] }

// harnessProviders names the one provider a vendor-locked harness runs on.
var harnessProviders = map[string]string{"claudecode": "anthropic", "codex": "openai"}

// opencodeProviders maps a registry name to the models.dev provider id opencode's -m takes.
var opencodeProviders = map[string]string{
	"anthropic": "anthropic", "openai": "openai", "google": "google", "moonshot": "moonshotai", "xai": "xai",
	"mistral": "mistral", "deepseek": "deepseek", "zai": "zai", "minimax": "minimax",
}

// Pick is a harness's best model on one board.
type Pick struct {
	Board, Updated string
	Rank           int
	Score          float64
	Provider, ID   string
	Name           string
	Flag           string // the --model value proveo run takes for the harness
}

// Badge names the board and rank, e.g. "Terminal-Bench 4.0 #1".
func (p Pick) Badge() string { return p.Board + " #" + strconv.Itoa(p.Rank) }

// Picks is target's best model on each board family that ranks one of its providers, in Families order.
func Picks(f Feed, target string, detected []string) []Pick {
	var out []Pick
	for _, family := range Families {
		b, ok := f.Current(family)
		if !ok {
			continue
		}
		if p, ok := pickOn(b, target, detected); ok {
			out = append(out, p)
		}
	}
	return out
}

// ReviewPick is the first pick in Families order: Terminal-Bench, else the Vals Index.
func ReviewPick(f Feed, target string, detected []string) (Pick, bool) {
	picks := Picks(f, target, detected)
	if len(picks) == 0 {
		return Pick{}, false
	}
	return picks[0], true
}

func pickOn(b Board, target string, detected []string) (Pick, bool) {
	for _, e := range b.Top {
		prov := Provider(e.Vendor)
		if prov == "" {
			continue
		}
		flag, ok := flagFor(target, prov, e.ID, detected)
		if !ok {
			continue
		}
		return Pick{Board: b.Name, Updated: b.Updated, Rank: e.Rank, Score: e.Score,
			Provider: prov, ID: e.ID, Name: e.Name, Flag: flag}, true
	}
	return Pick{}, false
}

func flagFor(target, prov, id string, detected []string) (string, bool) {
	if want, locked := harnessProviders[target]; locked {
		return id, prov == want
	}
	if target != "opencode" || !slices.Contains(detected, prov) {
		return "", false
	}
	return opencodeProviders[prov] + "/" + id, true
}
