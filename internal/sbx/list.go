// SPEC: _spec/internal/results/result-store.puml, _spec/internal/sbx/kit-lifecycle.puml
package sbx

import (
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// Listed is one sandbox as `sbx ls --json` reports it.
type Listed struct {
	ID         string       `json:"id"`
	Name       string       `json:"name"`
	Agent      string       `json:"agent"`
	Status     string       `json:"status"`
	Workspaces []string     `json:"workspaces"`
	Ports      []ListedPort `json:"ports"`
}

// ListedPort is one published port of a listed sandbox.
type ListedPort struct {
	HostIP      string `json:"host_ip"`
	HostPort    int    `json:"host_port"`
	SandboxPort int    `json:"sandbox_port"`
	Protocol    string `json:"protocol"`
}

// Running reports whether the sandbox is up.
func (l Listed) Running() bool { return strings.EqualFold(l.Status, "running") }

// listJSON is `sbx ls --json`; tests replace it.
var listJSON = func() ([]byte, error) { return bounded(Binary, "ls", "--json") }

// List reads every sandbox sbx knows. ok is false when sbx gave no listing that parses.
// An empty listing is returned as it is: it can be a busy daemon as well as an empty host.
func List() (rows []Listed, ok bool) {
	rows, err := Inventory()
	return rows, err == nil
}

// Inventory is List with sbx's own words for a missing listing.
// SPEC: _spec/internal/schedule/resource-queue.puml (INVENTORY FAULTS)
func Inventory() ([]Listed, error) {
	out, err := listJSON()
	if err != nil {
		return nil, fmt.Errorf("sbx ls: %s", stderrLine(err))
	}
	rows, err := ParseListing(out)
	if err != nil {
		return nil, fmt.Errorf("sbx ls: %w", err)
	}
	return rows, nil
}

// stderrLine is the first line a failed command wrote to stderr, or err itself when it wrote none.
func stderrLine(err error) string {
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		for line := range strings.Lines(string(exit.Stderr)) {
			if line = strings.TrimSpace(line); line != "" {
				return line
			}
		}
	}
	return err.Error()
}

// ParseListing reads `sbx ls --json`: a bare array since sbx 0.48, {"sandboxes": [...]} before it.
func ParseListing(out []byte) ([]Listed, error) {
	var bare []Listed
	if err := json.Unmarshal(out, &bare); err == nil && bare != nil {
		return bare, nil
	}
	var wrapped struct {
		Sandboxes []Listed `json:"sandboxes"`
	}
	if err := json.Unmarshal(out, &wrapped); err != nil {
		return nil, err
	}
	if wrapped.Sandboxes == nil {
		return nil, errors.New("sbx inventory has no sandbox array")
	}
	return wrapped.Sandboxes, nil
}
