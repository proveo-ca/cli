//go:build e2e && !windows

// SPEC: _spec/internal/sbx/kit-image-source.puml
package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/proveo-ca/proveo/internal/backend/sandbox"
	"github.com/proveo-ca/proveo/internal/sbx"
)

func TestCodexAdhocCreatePreservesHostEnvironment(t *testing.T) {
	failSkipsWhenOptedIn(t, dashboardLiveGate)
	requireSbx(t)
	image := harnessImage(t, "codex")
	proveo := buildProveo(t)
	home, state, work := t.TempDir(), t.TempDir(), t.TempDir()
	work, err := filepath.EvalSymlinks(work)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(work, "README.md"), []byte("Codex create fixture\n"))

	ctx, cancel := context.WithTimeout(t.Context(), durationEnv(t, "PROVEO_TEST_TIMEOUT", 8*time.Minute))
	defer cancel()
	env := append(childEnvArgsNoCredential(t), "PROVEO_ENV_FILE=/dev/null", "PROVEO_HOME="+home, "PROVEO_STATE_ROOT="+state,
		"PROVEO_MOUNT_GH_CONFIG=0", "PROVEO_AUTO_INSTALL_TOOLS=false")
	args := append(env, proveo, "run", "codex", "--new", "--yes",
		"--input", work, "--image", image, "--", "--version")
	cmd := exec.CommandContext(ctx, "env", args...)
	cmd.Dir = work
	out, err := runCodexCreateFixture(t, cmd, cancel, func() {
		cleanCodexCreateFixture(t, state, work)
	})
	version := slices.ContainsFunc(strings.Split(stripSGR(string(out)), "\n"), func(line string) bool {
		return strings.HasPrefix(strings.TrimSpace(line), "codex-cli ")
	})
	if err != nil || !version {
		t.Fatalf("Codex did not start and print its version: %v\n%s", err, out)
	}
}

func runCodexCreateFixture(t *testing.T, cmd *exec.Cmd, cancel context.CancelFunc, cleanup func()) ([]byte, error) {
	t.Helper()
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}
	cmd.WaitDelay = time.Second
	done := make(chan struct{})
	defer close(done)
	registerInterruptCleanup(t, func() {
		cancel()
		<-done
		cleanup()
	})
	return cmd.CombinedOutput()
}

func cleanCodexCreateFixture(t *testing.T, state, work string) {
	t.Helper()
	instances, err := sandbox.WorkspaceInstances(state, work)
	if err != nil {
		t.Errorf("read Codex test instances: %v", err)
		return
	}
	for _, instance := range instances {
		if instance.Target != "codex" {
			continue
		}
		if instance.Attempt != "" || instance.VMID != "" {
			if out, err := removeSandbox(t, instance.Name); err != nil && sbx.Exists(instance.Name) {
				t.Errorf("clean up %s: %v\n%s", instance.Name, err, out)
				continue
			}
		}
		if err := removeCodexCreateCache(instance.Name); err != nil {
			t.Errorf("clean up %s cache: %v", instance.Name, err)
		}
	}
}

func removeCodexCreateCache(name string) error {
	cache, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	dir := filepath.Join(cache, "proveo", "sbx-sandboxes")
	var cleanupErr error
	for _, path := range []string{
		filepath.Join(dir, name+".json"),
		filepath.Join(dir, name+".session"),
		filepath.Join(dir, "instance-leases", name+".lock"),
	} {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			cleanupErr = errors.Join(cleanupErr, err)
		}
	}
	return cleanupErr
}

const codexCreateInterruptDir = "PROVEO_TEST_CODEX_CREATE_INTERRUPT_DIR"

func TestCodexCreateCleansUpOnInterrupt(t *testing.T) {
	if dir := os.Getenv(codexCreateInterruptDir); dir != "" {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		cmd := exec.CommandContext(ctx, "sh", "-c", `"$1" -test.run='^TestCodexCreateFixtureChild$' & wait`, "sh", os.Args[0])
		_, _ = runCodexCreateFixture(t, cmd, cancel, func() {
			lock, err := os.OpenFile(filepath.Join(dir, "child.lock"), os.O_RDWR, 0)
			if err != nil {
				t.Error(err)
				return
			}
			defer lock.Close()
			if err := unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
				t.Errorf("fixture child still running at cleanup: %v", err)
				return
			}
			if err := os.WriteFile(filepath.Join(dir, "cleaned"), nil, 0o600); err != nil {
				t.Error(err)
			}
		})
		return
	}

	dir := t.TempDir()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestCodexCreateCleansUpOnInterrupt$")
	cmd.Env = append(os.Environ(), codexCreateInterruptDir+"="+dir)
	cmd.WaitDelay = time.Second
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if !waitUntil(8*time.Second, func() bool {
		_, err := os.Stat(filepath.Join(dir, "ready"))
		return err == nil
	}) {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatalf("fixture child did not start:\n%s", out.String())
	}
	signalErr := cmd.Process.Signal(os.Interrupt)
	exit, ok := errors.AsType[*exec.ExitError](cmd.Wait())
	if signalErr != nil || !ok || exit.ExitCode() != 130 {
		t.Fatalf("fixture SIGINT = %v, exit = %v:\n%s", signalErr, exit, out.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "cleaned")); err != nil {
		t.Fatalf("cleanup did not run after the child stopped: %v\n%s", err, out.String())
	}
}

func TestCodexCreateFixtureChild(t *testing.T) {
	dir := os.Getenv(codexCreateInterruptDir)
	if dir == "" {
		t.Skip("fixture child")
	}
	lock, err := os.OpenFile(filepath.Join(dir, "child.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "ready"), nil)
	<-time.After(20 * time.Second)
	t.Fatal("fixture child was not stopped")
}

func TestCodexCreateCleanupRemovesOnlyFixtureRecords(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	cache, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	const live, gone = "codex-adhoc-fixture", "codex-adhoc-gone"
	state, work, bin := t.TempDir(), t.TempDir(), t.TempDir()
	calls := filepath.Join(bin, "calls")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("PROVEO_TEST_CODEX_REMOVE_CALLS", calls)
	const script = `#!/bin/sh
printf '%s\n' "$*" >> "$PROVEO_TEST_CODEX_REMOVE_CALLS"
if [ "$3" = codex-adhoc-gone ]; then
  printf '%s\n' "ERROR: no sandbox named '$3'" >&2
  exit 1
fi
`
	if err := os.WriteFile(filepath.Join(bin, sbx.Binary), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	cacheDir := filepath.Join(cache, "proveo", "sbx-sandboxes")
	var fixturePaths []string
	for _, name := range []string{live, gone} {
		recordDir := filepath.Join(state, "instances", name)
		if err := os.MkdirAll(recordDir, 0o700); err != nil {
			t.Fatal(err)
		}
		record, err := json.Marshal(sandbox.Instance{ID: name, Name: name, Target: "codex", Workspace: work, Attempt: "run"})
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(recordDir, "instance.json"), record)
		fixturePaths = append(fixturePaths, name+".json", name+".session", filepath.Join("instance-leases", name+".lock"))
	}
	sharedPaths := []string{"codex-other.json", filepath.Join("instance-leases", "codex-other.lock"), filepath.Join("admission", "leases.json")}
	for _, path := range append(slices.Clone(fixturePaths), sharedPaths...) {
		path = filepath.Join(cacheDir, path)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		writeFile(t, path, nil)
	}
	cleanCodexCreateFixture(t, state, work)
	if got := readIn(bin, "calls"); got != "rm --force "+live+"\nrm --force "+gone+"\nls\n" {
		t.Errorf("sbx cleanup calls = %q", got)
	}
	for _, path := range fixturePaths {
		if _, err := os.Stat(filepath.Join(cacheDir, path)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("fixture cache file %s was not removed: %v", path, err)
		}
	}
	for _, path := range sharedPaths {
		if _, err := os.Stat(filepath.Join(cacheDir, path)); err != nil {
			t.Errorf("shared cache file %s was affected: %v", path, err)
		}
	}
}
