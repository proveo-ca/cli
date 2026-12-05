// SPEC: _spec/_plans/codex-sbx-readiness-and-recovery.puml
package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunnerReportsInstalledSBXOnPassAndFailure(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	scripts := map[string]string{
		"sbx":    "#!/bin/sh\ncase \"$1\" in version) echo 'sbx version: v0.45.0';; ls) exit 0;; esac\n",
		"go":     "#!/bin/sh\n[ \"$(command -v sbx)\" = \"$EXPECTED_SBX\" ] || exit 2\nexit \"$TEST_EXIT\"\n",
		"tparse": "#!/bin/sh\n/bin/cat\n",
	}
	for name, body := range scripts {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("EXPECTED_SBX", filepath.Join(dir, "sbx"))
	for _, tc := range []struct {
		exit string
		want int
		args []string
	}{
		{"0", 0, []string{"-no-images"}},
		{"1", 1, []string{"-no-images", "-sbx-version=0.45.0"}},
	} {
		t.Setenv("TEST_EXIT", tc.exit)
		var out, stderr bytes.Buffer
		got := run(tc.args, noEnv, ".", &out, &stderr, neverPick(t))
		if got != tc.want || !strings.HasSuffix(out.String(), "sbx version used by E2E: 0.45.0\n") {
			t.Fatalf("exit %d, stdout %q, stderr %q", got, out.String(), stderr.String())
		}
	}
}

func TestSBXPreflightStopsBeforeImageGate(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	var out, stderr bytes.Buffer
	got := run([]string{"-full", "codex"}, noEnv, ".", &out, &stderr, neverPick(t))
	if got != 1 || out.String() != "sbx tested: none (preflight failed)\n" {
		t.Fatalf("exit %d, stdout %q, stderr %q", got, out.String(), stderr.String())
	}
}

func TestSBXVersionPrintOnlyDoesNotNeedHostTools(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	var out, stderr bytes.Buffer
	got := run([]string{"-print", "-no-images", "-sbx-version=0.54.2"}, noEnv, ".", &out, &stderr, neverPick(t))
	if got != 0 || !strings.HasPrefix(out.String(), "# sbx release 0.54.2\n") {
		t.Fatalf("exit %d, stdout %q, stderr %q", got, out.String(), stderr.String())
	}
}

func TestRunnerSelectsCachedSBXAcrossPasses(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("PATH", dir)
	t.Setenv("XDG_CACHE_HOME", dir)
	cache, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	selected := filepath.Join(cache, "proveo", "e2e-sbx", "0.54.2", "bin")
	if err := os.MkdirAll(selected, 0o700); err != nil {
		t.Fatal(err)
	}
	scripts := map[string]string{
		filepath.Join(dir, "sbx"):      "#!/bin/sh\necho 'sbx v0.45.0'\n",
		filepath.Join(selected, "sbx"): "#!/bin/sh\ncase \"$1\" in version) echo 'sbx v0.54.2';; ls) exit 0;; esac\n",
		filepath.Join(dir, "go"):       "#!/bin/sh\n[ \"$(command -v sbx)\" = \"$EXPECTED_SBX\" ] || exit 2\necho '.run' >> \"$E2E_RUNS\"\n",
		filepath.Join(dir, "tparse"):   "#!/bin/sh\n/bin/cat\n",
	}
	for file, body := range scripts {
		if err := os.WriteFile(file, []byte(body), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	runs := filepath.Join(dir, "runs")
	t.Setenv("E2E_RUNS", runs)
	t.Setenv("EXPECTED_SBX", filepath.Join(selected, "sbx"))
	var out, stderr bytes.Buffer
	status := run([]string{"-no-images", "-full", "-sbx-version=0.54.2", "codex"}, noEnv, ".", &out, &stderr, neverPick(t))
	if status != 0 || !strings.HasSuffix(out.String(), "sbx version used by E2E: 0.54.2\n") {
		t.Fatalf("status %d, stdout %q, stderr %q", status, out.String(), stderr.String())
	}
	if data, err := os.ReadFile(runs); err != nil || string(data) != ".run\n.run\n" {
		t.Fatalf("selected release did not run both suite and ladder: %q, %v", data, err)
	}
}
