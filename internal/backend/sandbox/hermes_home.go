// SPEC: _spec/_plans/hermes-shared-home-ownership.puml
package sandbox

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/proveo-ca/proveo/internal/sbx"
)

type hermesHomeOwner struct {
	Name string
	VMID string
}

type hermesHomeLease struct {
	home, record, name string
	lock               *os.File
}

func acquireHermesHome(cfg sbx.RunConfig) (*hermesHomeLease, error) {
	home := envValue(cfg.Env, "HERMES_HOME")
	if home == "" {
		return nil, nil
	}
	home, err := filepath.Abs(home)
	if err != nil {
		return nil, err
	}
	home = canonicalInstancePath(home)
	parent := filepath.Dir(home)
	stem := filepath.Join(parent, ".proveo-hermes-owner-"+digest(home))
	l := &hermesHomeLease{home: home, record: stem + ".json", name: cfg.Name}
	f, err := os.OpenFile(stem+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	busy, err := tryProfileLock(f)
	if err != nil {
		_ = f.Close()
		if busy {
			owner, _ := l.read()
			name := owner.Name
			if name == "" {
				return nil, fmt.Errorf("cannot claim Hermes home %s: another launch is claiming it", home)
			}
			return nil, fmt.Errorf("cannot claim Hermes home %s: in use by %s; attach to its terminal or SSH session", home, name)
		}
		return nil, fmt.Errorf("lock Hermes home %s: %w", home, err)
	}
	l.lock = f
	if err := l.claim(); err != nil {
		_ = f.Close()
		return nil, err
	}
	return l, nil
}

func (l *hermesHomeLease) read() (hermesHomeOwner, error) {
	var owner hermesHomeOwner
	body, err := os.ReadFile(l.record)
	if errors.Is(err, os.ErrNotExist) {
		return owner, nil
	}
	if err != nil {
		return owner, err
	}
	if err := json.Unmarshal(body, &owner); err != nil || owner.Name == "" {
		return owner, fmt.Errorf("cannot verify Hermes home owner in %s", l.record)
	}
	return owner, nil
}

func (l *hermesHomeLease) write(id string) error {
	body, err := json.Marshal(hermesHomeOwner{Name: l.name, VMID: id})
	if err != nil {
		return err
	}
	return writePrivateRecord(l.record, body)
}

func (l *hermesHomeLease) claim() error {
	owner, err := l.read()
	if err != nil {
		return err
	}
	rows, err := listSandboxes()
	if err != nil {
		return fmt.Errorf("cannot verify Hermes home %s ownership: %w", l.home, err)
	}
	var selected *sbx.Listed
	ownerListed := false
	for _, row := range rows {
		if row.Name == owner.Name {
			if ownerListed || row.ID == "" || (owner.VMID != "" && row.ID != owner.VMID) || !hermesHomeMounted(row, l.home) {
				return fmt.Errorf("cannot verify Hermes home owner %s; inspect sbx ls", owner.Name)
			}
			ownerListed = true
		}
		if row.Name == l.name {
			if selected != nil || row.ID == "" || row.Agent != sbx.AgentName("hermes") || !hermesHomeMounted(row, l.home) {
				return fmt.Errorf("cannot verify Hermes home %s for sandbox %s; inspect sbx ls", l.home, l.name)
			}
			if !row.Running() && !hermesVMStopped(row.Status) && !strings.EqualFold(row.Status, "created") {
				return fmt.Errorf("cannot attach to Hermes sandbox %s in state %q", l.name, row.Status)
			}
			selected = &row
		}
		if row.Name != l.name && hermesHomeMounted(row, l.home) && !hermesVMStopped(row.Status) {
			return fmt.Errorf("cannot claim Hermes home %s: in use by %s; stop that sandbox or attach to it", l.home, row.Name)
		}
	}
	if owner.Name != "" && !ownerListed {
		if owner.VMID == "" {
			return fmt.Errorf("cannot verify the pending Hermes sandbox %s; inspect sbx ls and confirm it is absent before clearing %s", owner.Name, l.record)
		}
		if sbx.Exists(owner.Name) {
			return fmt.Errorf("cannot establish whether Hermes sandbox %s stopped; inspect sbx ls", owner.Name)
		}
	}
	if selected != nil {
		return l.write(selected.ID)
	}
	return nil
}

func hermesHomeMounted(row sbx.Listed, home string) bool {
	return slices.ContainsFunc(row.Workspaces, func(path string) bool {
		return !strings.HasSuffix(path, ":ro") && canonicalInstancePath(path) == home
	})
}

func hermesVMStopped(status string) bool {
	switch strings.ToLower(status) {
	case "stopped", "exited":
		return true
	default:
		return false
	}
}

func (l *hermesHomeLease) bind() error {
	if l == nil {
		return nil
	}
	row, err := inventoryInstance(l.name)
	if err != nil {
		return err
	}
	if row == nil || row.Agent != sbx.AgentName("hermes") || !hermesHomeMounted(*row, l.home) {
		return fmt.Errorf("sbx did not verify %s as the owner of Hermes home %s", l.name, l.home)
	}
	owner, err := l.read()
	if err != nil {
		return err
	}
	if owner.Name != l.name || (owner.VMID != "" && owner.VMID != row.ID) {
		return fmt.Errorf("cannot attach to Hermes sandbox %s: its identity changed", l.name)
	}
	return l.write(row.ID)
}

func (l *hermesHomeLease) close(removed bool) {
	if l == nil {
		return
	}
	defer l.lock.Close()
	if removed {
		_ = os.Remove(l.record)
	}
}
