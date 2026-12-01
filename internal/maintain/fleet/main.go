// SPEC: _spec/internal/maintain/image-build-deploy.puml
// Command fleet builds, deploys or tests harness images and, with -cli, the CLI; mise run build, deploy and test-images call it.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/proveo-ca/proveo/internal/cdn/release"
	"github.com/proveo-ca/proveo/internal/maintain"
	"github.com/proveo-ca/proveo/internal/ui"
	"github.com/proveo-ca/proveo/internal/vals"
)

const usage = "usage: fleet [-tag=<tag>] [-no-cache] [-print] [-vals] [-cli [-cli-version=<vX.Y.Z>] [-yes]] build|deploy|test [<target>...|all]"

func main() {
	cwd, err := os.Getwd()
	if err != nil {
		ui.Failf("%v", err)
		os.Exit(1)
	}
	os.Exit(run(os.Args[1:], os.Getenv, cwd, os.Stdout, os.Stderr))
}

// run parses args, then runs one fleet verb; it returns the process exit code.
func run(args []string, getenv func(string) string, cwd string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("fleet", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { fmt.Fprintln(stderr, usage) }
	tag := fs.String("tag", "", "image tag (build: local, deploy: latest)")
	noCache := fs.Bool("no-cache", false, "pass --no-cache to docker buildx build")
	printOnly := fs.Bool("print", false, "print the plan instead of running it")
	cli := fs.Bool("cli", false, "build: go install the CLI; deploy: publish and tag from an approved commit")
	cliVersion := fs.String("cli-version", "", "deploy -cli: explicit vX.Y.Z")
	yes := fs.Bool("yes", false, "deploy -cli: answer the release confirmation")
	refreshVals := fs.Bool("vals", false, "build: first rewrite internal/vals/llms-full.txt from Vals AI's feed")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	rest := fs.Args()
	if len(rest) == 0 || (rest[0] != "build" && rest[0] != "deploy" && rest[0] != "test") ||
		(len(rest) == 1 && !*cli && !*refreshVals && rest[0] != "test") || (*cli && rest[0] == "test") ||
		(*refreshVals && rest[0] != "build") {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	pr := ui.New(stderr)
	if *refreshVals {
		if err := valsVerb(*printOnly, cwd, stdout, pr); err != nil {
			pr.Failf("%v", err)
			return 1
		}
		if len(rest) == 1 && !*cli {
			return 0
		}
	}
	if *cli && rest[0] == "deploy" {
		if err := release.ValidVersion(*cliVersion); err != nil {
			pr.Failf("%v; use mise run deploy [<target>] --cli vX.Y.Z", err)
			return 2
		}
	}
	if rest[0] == "test" && (len(rest) == 1 || len(rest) == 2 && rest[1] == "all") {
		if err := maintain.RunImageGate(*printOnly, stdout); err != nil {
			pr.Failf("%v", err)
			return 1
		}
		return 0
	}
	if *cli {
		if err := cliVerb(rest[0], *cliVersion, *yes, *printOnly, cwd, stdout, pr); err != nil {
			pr.Failf("%v", err)
			return 1
		}
	}
	if len(rest) == 1 {
		return 0
	}
	defs, err := maintain.DefsDir(getenv, cwd)
	if err != nil {
		pr.Failf("%v", err)
		return 1
	}
	if err := maintain.Fleet(rest[0], strings.Join(rest[1:], " "), *tag, *noCache, *printOnly, defs, stdout); err != nil {
		pr.Failf("%v", err)
		return 1
	}
	return 0
}

// valsVerb rewrites the tracked Vals AI snapshot, or prints the request it would make.
// SPEC: _spec/internal/vals/best-models.puml (SNAPSHOT)
func valsVerb(printOnly bool, root string, stdout io.Writer, pr *ui.Printer) error {
	path := filepath.Join(root, "internal", "vals", "llms-full.txt")
	if printOnly {
		fmt.Fprintln(stdout, "# vals")
		fmt.Fprintf(stdout, "GET %s > %s\n", vals.URL, path)
		return nil
	}
	f, err := vals.Refresh(context.Background(), http.DefaultClient, vals.URL, path)
	if err != nil {
		return err
	}
	var dates []string
	for _, family := range vals.Families {
		b, _ := f.Current(family)
		dates = append(dates, b.Name+" "+b.Updated)
	}
	pr.Okf("rewrote %s (%s); land it by PR before deploy --cli", path, strings.Join(dates, ", "))
	return nil
}

// cliVerb runs or previews the requested CLI operation.
func cliVerb(verb, version string, yes, printOnly bool, root string, stdout io.Writer, pr *ui.Printer) error {
	if printOnly {
		fmt.Fprintln(stdout, "# cli")
	}
	if verb == "build" {
		if err := maintain.RunPlan(maintain.CLIBuildPlan(root), maintain.PlanIO{PrintOnly: printOnly, Out: stdout}); err != nil {
			return err
		}
		if !printOnly {
			pr.Okf("installed proveo and proveo-entrypoint into GOPATH/bin; proveo --version reads dev@<sha>")
		}
		return nil
	}
	if printOnly {
		for _, line := range release.Plan(version) {
			fmt.Fprintln(stdout, line)
		}
		return nil
	}
	return release.Deploy(release.Repo{Root: root}, version, release.DefaultSteps(root, yes, pr), pr)
}
