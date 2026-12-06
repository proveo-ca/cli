// SPEC: _spec/internal/results/result-store.puml
package sandbox

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/proveo-ca/proveo/internal/proveohome"
	"github.com/proveo-ca/proveo/internal/results"
	"github.com/proveo-ca/proveo/internal/sbx"
	"github.com/proveo-ca/proveo/internal/ui"
)

// listSandboxes is sbx.Inventory; tests replace it.
var listSandboxes = sbx.Inventory

// errNoListing is what a verb returns when sbx cannot say which sandboxes exist.
var errNoListing = errors.New("sbx gave no listing of its sandboxes; nothing was changed — run again once `sbx ls` answers")

// trustedListing is sbx's listing when it can prove a sandbox gone. An empty listing
// cannot: a busy daemon prints one too.
func trustedListing() ([]sbx.Listed, error) {
	rows, err := listSandboxes()
	if err != nil || len(rows) == 0 {
		return nil, errNoListing
	}
	return rows, nil
}

// RemoveKept carries home what sandbox name holds, saves its resume state, removes it and clears its entry; a running one needs stop,
// and an untrusted listing changes nothing. One closing line; a refusal is "× <name> — not removed", Reported.
// SPEC: _spec/internal/results/result-store.puml (THE VERBS)
func RemoveKept(name, resultsDir string, report func(string, ...any), stop bool, options ...RemoveOptions) error {
	var opts RemoveOptions
	if len(options) != 0 {
		opts = options[0]
	}
	named := profileSandbox.MatchString(name)
	if named {
		release, err := profileLease(name)
		if err != nil {
			return notRemoved(name, err, err.Error())
		}
		defer release()
	} else {
		release, err := instanceLease(name)
		if err != nil {
			return notRemoved(name, err, err.Error())
		}
		defer release()
	}
	i, err := readInstance(filepath.Dir(resultsDir), name)
	if err != nil {
		return notRemoved(name, err, err.Error())
	}
	if was := readReceipt(name); i == nil && was != nil && was.InstanceID != "" {
		err := fmt.Errorf("sandbox %s has a managed receipt but no instance record in this state directory", name)
		return notRemoved(name, err, err.Error())
	}
	rows, err := trustedListing()
	if err != nil {
		return notRemoved(name, err, "sbx gave no listing of its sandboxes", "`proveo rm "+name+"` tries again once `sbx ls` answers")
	}
	index := slices.IndexFunc(rows, func(r sbx.Listed) bool { return r.Name == name })
	if index < 0 {
		if named {
			_ = os.Remove(receiptPath(name))
		}
		return forgetKept(name, resultsDir)
	}
	row := rows[index]
	if i != nil {
		if err := i.checkVM(); err != nil {
			return notRemoved(name, err, err.Error())
		}
	}
	if named && !opts.DeleteBrowserProfile {
		return notRemoved(name, fmt.Errorf("%s holds a named browser profile", name), "`"+profileDeletion(name)+"` deletes the sandbox and its profile")
	}
	if row.Running() && !stop {
		return notRemoved(name, fmt.Errorf("%s is running; `proveo rm --stop %s` stops it, carries its work home and removes it", name, name),
			"it is running", keptFix(name, true))
	}
	openCode := opencodeTarget(strings.TrimPrefix(row.Agent, sbx.NamePrefix)) ||
		(i != nil && opencodeTarget(i.Target))
	if openCode {
		if row.ID == "" {
			return notRemoved(name, errors.New("OpenCode engine identity is unavailable"), "retry once sbx reports its engine ID")
		}
		if !opts.DiscardOpenCodeHistory && !row.Running() {
			if err := probeStoppedOpenCodeEngine(row, report); err != nil {
				return notRemoved(name, err, err.Error(), "keep the engine for reattach, or use --discard-opencode-history to delete its history and saved login")
			}
		}
	} else if opts.DiscardOpenCodeHistory {
		return notRemoved(name, errors.New("sandbox is not an OpenCode engine"), "--discard-opencode-history requires an OpenCode engine")
	}
	if row.Running() {
		report("sbx stop %s", name)
		if out, err := guestRun(sbx.StopArgs(name)...); err != nil {
			return notRemoved(name, fmt.Errorf("stop %s: %w: %s — it is kept", name, err, strings.TrimSpace(out)),
				"sbx stop: "+failure(err, out), "`proveo rm --stop "+name+"` tries again")
		}
	} else if err := unpublishHeld(name, report); err != nil {
		return notRemoved(name, err, ui.TildeIn(err.Error()), "`proveo rm "+name+"` tries again once the port is free")
	}
	in, cfg := keptInput(row, resultsDir)
	in.Instance = i
	if i.Isolated() {
		in.HomeRoot, in.RepoRoot = i.Home(in.HomeRoot), i.Repo
		if r := readReceipt(row.Name); r != nil && r.Source != "" {
			in.InstanceCloneRoot = r.Source
		} else if len(row.Workspaces) > 0 {
			in.InstanceCloneRoot = strings.TrimSuffix(row.Workspaces[0], ":ro")
		}
		if rel, ok := nestedRel(i.Repo, i.Workspace); ok {
			in.ScopeRel = rel
		}
		in.InstanceWork = i.worktree()
	}
	carried := NewBlock(func() {})
	if in.RepoRoot != "" && sbx.Gone(name) {
		return forgetKept(name, resultsDir)
	}
	if err := carryKept(in, cfg, report, carried); err != nil {
		carried.Print()
		return notRemoved(name, fmt.Errorf("%w — %s kept", err, name), "`proveo rm "+name+"` tries again")
	}
	carried.Print()
	if err := saveKept(name, carried); err != nil {
		return notRemoved(name, fmt.Errorf("%w — %s kept", err, name), "`proveo rm "+name+"` tries again; "+unsavedDelete(name))
	}
	if i != nil {
		if _, err := checkpointInstance(in.ctx(), in, agentWorkdir(in, cfg.Mounts), time.Time{}); err != nil {
			err = errors.Join(err, recordHistoryFailure(in, err))
			return notRemoved(name, err, err.Error())
		}
	}
	if i != nil {
		if err := i.checkVM(); err != nil {
			return notRemoved(name, err, err.Error())
		}
	}
	if openCode {
		running, err := openCodeRemovalRunning(row)
		if err != nil {
			return notRemoved(name, err, err.Error())
		}
		if running && !stop {
			err := fmt.Errorf("%s is running; pass --stop to stop it before removal", name)
			return notRemoved(name, err, err.Error())
		}
		if !opts.DiscardOpenCodeHistory {
			if err := probeStoppedOpenCodeEngine(row, report); err != nil {
				return notRemoved(name, err, err.Error(), "keep the engine for reattach, or use --discard-opencode-history to delete its history and saved login")
			}
		} else if err := stopOpenCodeForRemoval(row, report); err != nil {
			return notRemoved(name, err, err.Error())
		}
	}
	report("sbx rm --force %s", name)
	if out, err := guestRun(sbx.RemoveArgs(name)...); err != nil && !sbx.NotFound(out) {
		return notRemoved(name, fmt.Errorf("remove %s: %w: %s", name, err, strings.TrimSpace(out)),
			"sbx rm: "+failure(err, out), "check `sbx ls`, then `proveo rm "+name+"` again")
	}
	_ = os.Remove(receiptPath(name))
	_ = os.Remove(legacyOwnerRecord(name))
	if openCode && opts.DiscardOpenCodeHistory {
		report("OpenCode history and in-engine login discarded")
	}
	return settleKept(name, resultsDir, "removed")
}

// SPEC: _spec/_plans/opencode-engine-removal-history.puml
type RemoveOptions struct {
	DeleteBrowserProfile   bool
	DiscardOpenCodeHistory bool
}

func requireEmptyOpenCodeEngine(row sbx.Listed) error {
	out, err := guestRun(sbx.OpenCodeHistoryPresentArgs(row.Name)...)
	switch {
	case exitCodeOf(err) == sbx.OpenCodeExportNone:
		return nil
	case err == nil:
		return errors.New("OpenCode history or saved login may still be in the engine")
	default:
		return fmt.Errorf("could not verify that the OpenCode history store is empty: %s", failure(err, out))
	}
}

func probeStoppedOpenCodeEngine(row sbx.Listed, report func(string, ...any)) error {
	probeErr := requireEmptyOpenCodeEngine(row)
	return errors.Join(probeErr, stopOpenCodeForRemoval(row, report))
}

func stopOpenCodeForRemoval(row sbx.Listed, report func(string, ...any)) error {
	running, err := openCodeRemovalRunning(row)
	if err != nil || !running {
		return err
	}
	report("sbx stop %s", row.Name)
	if out, err := guestRun(sbx.StopArgs(row.Name)...); err != nil {
		return fmt.Errorf("stop OpenCode engine before deletion: %s", failure(err, out))
	}
	running, err = openCodeRemovalRunning(row)
	if err != nil {
		return err
	}
	if running {
		return errors.New("OpenCode engine is still running after stopping it")
	}
	return nil
}

func openCodeRemovalRunning(previous sbx.Listed) (bool, error) {
	rows, err := trustedListing()
	if err != nil {
		return false, err
	}
	for _, row := range rows {
		if row.Name == previous.Name && row.ID == previous.ID {
			switch strings.ToLower(row.Status) {
			case "running":
				return true, nil
			case "stopped", "created", "exited":
				return false, nil
			}
		}
	}
	return false, errors.New("OpenCode engine identity or status could not be verified before deletion")
}

// saveKept saves the kept sandbox's resume state behind its live step; a failure is a ⚠ item in out
// and an error, so the sandbox stays. An image older than the guarded save is skipped with a ⚠.
// SPEC: _spec/internal/sbx/state-sync.puml
func saveKept(name string, out *Block) error {
	var said string
	err := shown(stepState, func() (err error) {
		said, err = guestRun(sbx.GuardedSaveStateArgs(name)...)
		return err
	})
	switch {
	case err == nil:
		return nil
	case exitCodeOf(err) == sbx.SaveStateUnguarded:
		out.Item(Item{Warn: true, Text: "resume state — not saved", Detail: []string{"its image predates the save that waits for the restore, so `proveo rm` skips it"}})
		return nil
	}
	out.Item(Item{Warn: true, Text: "resume state — not saved", Detail: []string{failure(err, said)}})
	return errors.New(keptUnsaved)
}

// carryKept brings home what the kept sandbox holds into out: a clone's work, behind the clone-mode
// probe's live step, and an OpenCode engine's history. It returns an error while work stays only
// in the sandbox, with an item in out that says which.
func carryKept(in Input, cfg sbx.RunConfig, report func(string, ...any), out *Block) error {
	if in.RepoRoot != "" {
		var clones bool
		if err := shown(stepCloneMode, func() (err error) {
			clones, err = sandboxClone(in, cfg.Name)
			return err
		}); err != nil {
			out.Item(Item{Warn: true, Text: "clone mode — unknown", Detail: []string{failure(err, "")}})
			return fmt.Errorf("cannot tell whether it holds a clone, so its work may be only there: %w", err)
		}
		if clones {
			report("carrying its work home from %s", cfg.Name)
			in.Clone, in.CloneKnown = true, true
			if err := PreserveClone(in, cfg, out); err != nil {
				if !slices.ContainsFunc(out.items, func(it Item) bool { return it.Warn }) {
					out.Item(Item{Warn: true, Text: "work — not carried home", Detail: []string{failure(err, "")}})
				}
				return err
			}
		}
	}
	return nil
}

// forgetKept closes `proveo rm` of a sandbox sbx does not list: its entry cleared when a run kept
// it, a ⚠ that exits 0 when none did.
func forgetKept(name, resultsDir string) error {
	if !slices.ContainsFunc(results.List(resultsDir), func(e results.Entry) bool { return e.Kind == results.Kept && e.Key == name }) {
		Item{Warn: true, Text: name + " — no such sandbox", Detail: []string{"sbx lists none, and no run kept one by that name"}}.print()
		return nil
	}
	return settleKept(name, resultsDir, "already gone")
}

// settleKept clears name's kept entry and closes on "✓ <name> — <done>"; an entry it cannot clear
// closes on a ⚠ that says so.
func settleKept(name, resultsDir, done string) error {
	if err := results.Remove(resultsDir, results.Kept, name); err != nil {
		return refused(Item{Warn: true, Text: name + " — " + done + ", its entry stays", Detail: []string{failure(err, "")}}, err)
	}
	ui.Okf("%s — %s", name, done)
	return nil
}

// notRemoved closes `proveo rm` on "× <name> — not removed" with detail dim under it, and returns err Reported.
func notRemoved(name string, err error, detail ...string) error {
	return refused(Item{Fail: true, Text: name + " — not removed", Detail: detail}, err)
}

// refused prints it and returns err as one main prints nothing for.
func refused(it Item, err error) error {
	it.print()
	return Reported{Err: err}
}

// keptInput rebuilds what the carry needs from the sandbox's listing and its store entry.
func keptInput(row sbx.Listed, resultsDir string) (Input, sbx.RunConfig) {
	in := Input{
		Target:     strings.TrimPrefix(row.Agent, sbx.NamePrefix),
		Sid:        fmt.Sprintf("proveo-%d-%d-rm", time.Now().Unix(), os.Getpid()),
		HomeRoot:   proveohome.Root(os.Getenv),
		ResultsDir: resultsDir,
	}
	cfg := sbx.RunConfig{Name: row.Name}
	if len(row.Workspaces) > 0 {
		cfg.Mounts = []sbx.Mount{{Host: row.Workspaces[0]}}
		in.RepoRoot = gitTop(row.Workspaces[0])
	}
	if r := readReceipt(row.Name); r != nil {
		in.OutputDir = r.OutputDir
	}
	for _, e := range results.List(resultsDir) {
		if e.Kind != results.Kept || e.Key != row.Name {
			continue
		}
		if e.Repo != "" {
			in.RepoRoot = e.Repo
		}
		if e.Output != "" {
			in.OutputDir = e.Output
		}
	}
	return in, cfg
}

// gitTop is the repository dir sits in, or "" outside one.
func gitTop(dir string) string {
	out, err := exec.Command("git", "-C", dir, "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// ReconcileResults drops entries that no longer describe anything: a kept sandbox sbx
// no longer lists, a carried session whose repository is gone, and, for repo, carried
// refs that were deleted or that a branch now holds.
func ReconcileResults(resultsDir, repo string) {
	entries := results.List(resultsDir)
	if len(entries) == 0 {
		return
	}
	rows, listErr := trustedListing()
	listed := map[string]bool{}
	for _, r := range rows {
		listed[r.Name] = true
	}
	repo = results.Canonical(repo)
	for _, e := range entries {
		switch e.Kind {
		case results.Kept:
			if listErr == nil && !listed[e.Key] {
				_ = results.Remove(resultsDir, results.Kept, e.Key)
			}
		case results.Carried:
			if _, err := os.Stat(e.Repo); e.Repo != "" && errors.Is(err, os.ErrNotExist) {
				_ = results.Remove(resultsDir, results.Carried, e.Key)
				continue
			}
			if repo == "" || e.Repo != repo {
				continue
			}
			var ahead []results.Ref
			for _, r := range e.Refs {
				if n := results.Lead(repo, r.Name); n > 0 {
					ahead = append(ahead, results.Ref{Name: r.Name, Lead: n, Tip: r.Tip})
				}
			}
			if len(ahead) == 0 {
				_ = results.Remove(resultsDir, results.Carried, e.Key)
			} else if len(ahead) != len(e.Refs) {
				e.Refs = ahead
				_ = results.Put(resultsDir, e)
			}
		}
	}
}
