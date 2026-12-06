// SPEC: _spec/tests/testing-strategy.puml
package maintain

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"

	"golang.org/x/tools/cover"
)

const e2eCoverPackages = "./cmd/proveo,./internal/..."

func RunE2EWithCoverage(passes []E2EPass, root string, printOnly bool, out io.Writer) error {
	if printOnly {
		fmt.Fprintln(out, "# coverage: build the instrumented proveo CLI, collect its counters across passes, and report to cov/e2e/")
		return RunE2E(passes, root, true, out)
	}
	parent := filepath.Join(root, "cov", "e2e")
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	dir, err := os.MkdirTemp(parent, "run-")
	if err != nil {
		return err
	}
	bin := filepath.Join(dir, "proveo")
	defer func() { _ = os.Remove(bin) }()
	if err := e2eCoverageGo(root, out, "build", "-cover", "-covermode=atomic", "-coverpkg="+e2eCoverPackages, "-o", bin, "./cmd/proveo"); err != nil {
		return err
	}
	instrumented := slices.Clone(passes)
	for i := range instrumented {
		instrumented[i].Env = append(slices.Clone(instrumented[i].Env), "PROVEO_TEST_BIN="+bin, "GOCOVERDIR="+dir)
	}
	runErr := RunE2E(instrumented, root, false, out)
	return errors.Join(runErr, reportE2ECoverage(root, dir, out))
}

func reportE2ECoverage(root, dir string, out io.Writer) error {
	counters, err := filepath.Glob(filepath.Join(dir, "covcounters.*"))
	if err != nil {
		return err
	}
	if len(counters) == 0 {
		fmt.Fprintln(out, "Proveo CLI Go statement coverage unavailable (no subprocess counters collected)")
		return nil
	}
	profile := filepath.Join(dir, "coverage.out")
	if err := e2eCoverageGo(root, out, "tool", "covdata", "textfmt", "-i="+dir, "-o", profile); err != nil {
		return err
	}
	covered, total, err := e2eStatementCounts(profile)
	if err != nil {
		return err
	}
	functions, err := os.Create(filepath.Join(dir, "functions.txt"))
	if err != nil {
		return err
	}
	functionErr := e2eCoverageGo(root, functions, "tool", "cover", "-func="+profile)
	if err := errors.Join(functionErr, functions.Close()); err != nil {
		return err
	}
	fmt.Fprintf(out, "Proveo CLI Go statement coverage %.2f%% (%d/%d)\n", 100*float64(covered)/float64(total), covered, total)
	fmt.Fprintf(out, "Coverage profile and per-function statement report in %s\n", dir)
	return nil
}

func e2eStatementCounts(file string) (covered, total int, err error) {
	profiles, err := cover.ParseProfiles(file)
	if err != nil {
		return 0, 0, err
	}
	for _, profile := range profiles {
		for _, block := range profile.Blocks {
			total += block.NumStmt
			if block.Count > 0 {
				covered += block.NumStmt
			}
		}
	}
	if total == 0 {
		return 0, 0, errors.New("no statements in the Proveo CLI coverage profile")
	}
	return covered, total, nil
}

func e2eCoverageGo(root string, out io.Writer, args ...string) error {
	cmd := exec.Command("go", args...)
	cmd.Dir, cmd.Stdout, cmd.Stderr = root, out, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("E2E coverage go %s: %w", args[0], err)
	}
	return nil
}
