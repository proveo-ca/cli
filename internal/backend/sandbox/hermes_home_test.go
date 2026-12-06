// SPEC: _spec/_plans/hermes-shared-home-ownership.puml
package sandbox

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/proveo-ca/proveo/internal/sbx"
)

func TestHermesHomeLeaseSurvivesWrapperAndReleasesAfterStop(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	if err := os.Mkdir(home, 0o700); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(root, "alias")
	if err := os.Symlink(home, alias); err != nil {
		t.Skipf("cannot create home alias: %v", err)
	}
	var inventory []sbx.Listed
	available := true
	instanceInventory(t, root, func() ([]sbx.Listed, bool) { return inventory, available })
	claim := func(name, path string) (*hermesHomeLease, error) {
		return acquireHermesHome(sbx.RunConfig{Name: name, Env: []string{"HERMES_HOME=" + path}})
	}
	first, err := claim("first", home)
	if err != nil {
		t.Fatal(err)
	}
	if err := first.write(""); err != nil {
		t.Fatal(err)
	}
	if _, err := claim("second", alias); err == nil || !strings.Contains(err.Error(), "first") {
		t.Fatalf("concurrent alias claim = %v", err)
	}

	other, err := claim("other", t.TempDir())
	if err != nil {
		t.Fatalf("separate home could not launch: %v", err)
	}
	other.close(true)
	inventory = []sbx.Listed{{Name: "first", ID: "vm-first", Agent: sbx.AgentName("hermes"), Status: "running", Workspaces: []string{alias}}}
	if err := first.bind(); err != nil {
		t.Fatal(err)
	}
	first.close(false)
	available = false
	if _, err := claim("second", alias); err == nil {
		t.Fatal("inventory failure lost the running owner")
	}
	available = true
	if _, err := claim("second", alias); err == nil || !strings.Contains(err.Error(), "first") {
		t.Fatalf("claim after wrapper exit = %v", err)
	}
	same, err := claim("first", alias)
	if err != nil {
		t.Fatalf("same-VM reattach: %v", err)
	}
	same.close(false)

	inventory[0].ID = "unverified-replacement"
	inventory[0].Status = "stopped"
	if _, err := claim("second", alias); err == nil || !strings.Contains(err.Error(), "cannot verify") {
		t.Fatalf("claim with changed owner identity = %v", err)
	}
	inventory[0].ID = "vm-first"
	inventory[0].Status = "starting"
	if _, err := claim("second", alias); err == nil {
		t.Fatal("unsettled runtime state permitted takeover")
	}
	inventory[0].Status = "stopped"
	second, err := claim("second", alias)
	if err != nil {
		t.Fatalf("could not reuse stopped Hermes home: %v", err)
	}
	second.close(true)
	if _, err := os.Stat(second.record); !os.IsNotExist(err) {
		t.Fatalf("removal left an ownership record: %v", err)
	}
}

func TestHermesHomeLeasePreservesPendingVMWhenWrapperCrashes(t *testing.T) {
	home := t.TempDir()
	instanceInventory(t, home, func() ([]sbx.Listed, bool) { return nil, true })
	cfg := sbx.RunConfig{Name: "first", Env: []string{"HERMES_HOME=" + home}}
	first, err := acquireHermesHome(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := first.write(""); err != nil {
		t.Fatal(err)
	}
	first.close(false)
	cfg.Name = "second"
	if _, err := acquireHermesHome(cfg); err == nil || !strings.Contains(err.Error(), "pending Hermes sandbox first") {
		t.Fatalf("claim with unresolved pending owner = %v", err)
	}
}

func TestHermesHomeLeaseRejectsLegacyRunningSandbox(t *testing.T) {
	home := t.TempDir()
	instanceInventory(t, home, func() ([]sbx.Listed, bool) {
		return []sbx.Listed{{Name: "legacy", ID: "vm-legacy", Agent: sbx.AgentName("hermes"), Status: "running", Workspaces: []string{home}}}, true
	})
	_, err := acquireHermesHome(sbx.RunConfig{Name: "new", Env: []string{"HERMES_HOME=" + home}})
	if err == nil || !strings.Contains(err.Error(), "legacy") {
		t.Fatalf("legacy owner collision = %v", err)
	}
}
