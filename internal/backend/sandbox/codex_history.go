// SPEC: _spec/_plans/codex-sbx-readiness-and-recovery.puml
package sandbox

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/proveo-ca/proveo/internal/proveohome"
	"github.com/proveo-ca/proveo/internal/sbx"
)

var (
	codexHistoryDB = regexp.MustCompile(`failed to open thread history DB at ([^:\r\n]+):`)
	codexThreadID  = regexp.MustCompile(`(?i)rollout-[^\s/]*-([0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12})\.jsonl`)
)

func codexResumeCorruption(in Input, name string, lines []string) (Item, bool) {
	if Harness(in) != "codex" {
		return Item{}, false
	}
	full := strings.Join(strings.Fields(strings.Join(lines, " ")), " ")
	lower := strings.ToLower(full)
	if !strings.Contains(lower, "thread/resume") || !strings.Contains(lower, "thread history") ||
		!strings.Contains(lower, "database disk image is malformed") {
		return Item{}, false
	}
	item := Item{Warn: true, Text: "Codex resume — thread history SQLite is corrupt",
		Detail: []string{"sandbox: " + name}}
	if db := codexHistoryDB.FindStringSubmatch(full); db != nil && filepath.IsAbs(db[1]) {
		item.Detail = append(item.Detail, "database: "+db[1])
	}
	var thread string
	if match := codexThreadID.FindStringSubmatch(full); match != nil {
		thread = match[1]
	}
	if thread == "" {
		item.Detail = append(item.Detail, "thread ID unavailable in the bootstrap output")
		return item, true
	}
	item.Detail = append(item.Detail, "thread: "+thread)
	if in.HomeRoot != "" && hasCodexRollout(in.HomeRoot, thread) {
		item.Detail = append(item.Detail, "rollout: retained in Proveo home")
	} else if in.Instance != nil {
		if _, err := proveohome.FindCheckpoint(in.Instance.HistoryDir(), thread); err == nil {
			item.Detail = append(item.Detail, "rollout: retained in the instance checkpoint")
		} else {
			item.Detail = append(item.Detail, "rollout: unconfirmed; inspect the retained sandbox")
		}
	} else {
		item.Detail = append(item.Detail, "rollout: unconfirmed; inspect the retained sandbox")
	}
	item.Detail = append(item.Detail,
		"verify staged recovery: "+sbx.ShellLine([]string{"sbx", "exec", "-w", "/", name, "--", "bash", "-c",
			". /entrypoint-lib.sh && proveo_codex_history_recover \"$@\"", "bash", thread}),
		"append snapshot to test the last published generation",
		"keep the original database and its journal files; stop Codex writers before changing live state")
	return item, true
}

func hasCodexRollout(home, thread string) bool {
	matches, _ := filepath.Glob(filepath.Join(home, ".codex", "sessions", "*", "*", "*", "rollout-*-"+thread+".jsonl"))
	for _, match := range matches {
		if info, err := os.Stat(match); err == nil && info.Mode().IsRegular() {
			return true
		}
	}
	return false
}
