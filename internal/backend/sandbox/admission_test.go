// SPEC: _spec/internal/schedule/resource-queue.puml
package sandbox

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/proveo-ca/proveo/internal/sbx"
)

func TestDiskAdmissionReportsTheLimitingPathAndHeldOwners(t *testing.T) {
	oldDisk, oldList, oldDir := diskSample, listSandboxes, receiptDir
	t.Cleanup(func() { diskSample, listSandboxes, receiptDir = oldDisk, oldList, oldDir })
	root := t.TempDir()
	receiptDir = func() string { return root }
	listSandboxes = listingFrom(func() ([]sbx.Listed, bool) {
		return []sbx.Listed{{Name: "codex-present"}}, true
	})
	diskSample = func(string) (sbx.Capacity, error) {
		return sbx.Capacity{DiskFree: 64 << 30, ArtifactFree: 19 << 30,
			Storage: "/sbx-storage", ReservationBytes: 24 << 30, Reservation: "24g"}, nil
	}
	ledger := filepath.Join(root, "admission")
	if err := os.Mkdir(ledger, 0o700); err != nil {
		t.Fatal(err)
	}
	body := []byte(`[{"Name":"codex-present","Bytes":25769803776}]`)
	if err := os.WriteFile(filepath.Join(ledger, "leases.json"), body, 0o600); err != nil {
		t.Fatal(err)
	}
	err := CheckAdmission("/run-artifacts")
	if !errors.Is(err, ErrDiskWait) ||
		!strings.Contains(err.Error(), "available at retained state /run-artifacts") ||
		!strings.Contains(err.Error(), "already reserved (codex-present)") {
		t.Fatalf("admission reason: %v", err)
	}
}

func TestDiskAdmissionSerializesAndReconcilesLeases(t *testing.T) {
	oldDisk, oldList, oldDir, oldAuth := diskSample, listSandboxes, receiptDir, dockerAuth
	t.Cleanup(func() { diskSample, listSandboxes, receiptDir, dockerAuth = oldDisk, oldList, oldDir, oldAuth })
	root := t.TempDir()
	receiptDir = func() string { return root }
	dockerAuth = func() sbx.Auth { return sbx.AuthIn }
	known := true
	listSandboxes = listingFrom(func() ([]sbx.Listed, bool) { return []sbx.Listed{{Name: "outside-test"}}, known })
	diskSample = func(string) (sbx.Capacity, error) {
		return sbx.Capacity{DiskFree: 2 << 30, ArtifactFree: 1 << 30, ReservationBytes: 1 << 30, Reservation: "1g"}, nil
	}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for _, name := range []string{"codex-first", "codex-second"} {
		wg.Go(func() { results <- reserveDisk(root, name, name) })
	}
	wg.Wait()
	close(results)
	granted := 0
	for err := range results {
		if err == nil {
			granted++
		} else if !errors.Is(err, ErrDiskWait) {
			t.Fatalf("reservation: %v", err)
		}
	}
	if granted != 1 {
		t.Fatalf("granted %d reservations for one available slot", granted)
	}
	path := filepath.Join(root, "admission", "leases.json")
	dead := []byte(`[{"Name":"codex-gone","Attempt":"old","Bytes":1073741824,"PID":0}]`)
	if err := os.WriteFile(path, dead, 0o600); err != nil {
		t.Fatal(err)
	}
	known = false
	if err := reserveDisk(root, "codex-next", "next"); !errors.Is(err, ErrDiskWait) {
		t.Fatalf("unknown inventory accepted a reservation: %v", err)
	}
	known = true
	if err := reserveDisk(root, "codex-next", "next"); err != nil {
		t.Fatalf("confirmed missing VM held a disk lease: %v", err)
	}
}

func TestAdmissionNamesTheInventoryFault(t *testing.T) {
	oldList, oldDir, oldAuth := listSandboxes, receiptDir, dockerAuth
	t.Cleanup(func() { listSandboxes, receiptDir, dockerAuth = oldList, oldDir, oldAuth })
	root := t.TempDir()
	receiptDir = func() string { return root }
	listSandboxes = func() ([]sbx.Listed, error) { return nil, errors.New("sbx ls: ERROR: not signed in") }
	for _, c := range []struct {
		auth sbx.Auth
		want string
	}{
		{sbx.AuthOut, "Docker is not signed in; run `sbx login`"},
		{sbx.AuthUnknown, "waiting for sandbox disk: sbx inventory unavailable: sbx ls: ERROR: not signed in"},
		{sbx.AuthIn, "waiting for sandbox disk: sbx inventory unavailable: sbx ls: ERROR: not signed in"},
	} {
		dockerAuth = func() sbx.Auth { return c.auth }
		err := CheckAdmission(root)
		if !errors.Is(err, ErrDiskWait) {
			t.Errorf("auth %d: %v does not keep the task queued", c.auth, err)
		}
		if err == nil || err.Error() != c.want {
			t.Errorf("auth %d: reason %q, want %q", c.auth, err, c.want)
		}
	}
}

func TestTheDiskLedgerSumsTheLeasesItStillHolds(t *testing.T) {
	oldDir := receiptDir
	t.Cleanup(func() { receiptDir = oldDir })
	root := t.TempDir()
	receiptDir = func() string { return root }
	if got := DiskReserved(nil, true); got != 0 {
		t.Errorf("no ledger reserved %d bytes", got)
	}
	if err := os.MkdirAll(filepath.Join(root, "admission"), 0o700); err != nil {
		t.Fatal(err)
	}
	leases := `[{"Name":"listed","Bytes":34359738368,"PID":0},` +
		`{"Name":"launching","Bytes":34359738368,"PID":` + strconv.Itoa(os.Getpid()) + `},` +
		`{"Name":"gone","Bytes":34359738368,"PID":0}]`
	if err := os.WriteFile(filepath.Join(root, "admission", "leases.json"), []byte(leases), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := DiskReserved([]string{"listed"}, true); got != 64<<30 {
		t.Errorf("reserved %d GiB; want 64: a listed sandbox and a live launch hold, a gone one does not", got>>30)
	}
	if got := DiskReserved(nil, false); got != 96<<30 {
		t.Errorf("reserved %d GiB with no inventory; want all 96 held, as admission holds them", got>>30)
	}
}
