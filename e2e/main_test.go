//go:build e2e

// SPEC: _spec/_devops/agent-update-prompt.puml, _spec/cmd/proveo/run-session.puml
package e2e

import (
	"maps"
	"os"
	"os/signal"
	"sync"
	"testing"

	"github.com/proveo-ca/proveo/internal/agentupdate"
	"github.com/proveo-ca/proveo/internal/schedule"
)

var (
	interruptMu       sync.Mutex
	interrupting      bool
	interruptCleanups = make(map[*byte]func())
)

func registerInterruptCleanup(t *testing.T, cleanup func()) {
	t.Helper()
	cleanup = sync.OnceFunc(cleanup)
	key := new(byte)
	interruptMu.Lock()
	if interrupting {
		interruptMu.Unlock()
		t.Skip("test interrupt in progress")
	}
	interruptCleanups[key] = cleanup
	interruptMu.Unlock()
	t.Cleanup(func() {
		cleanup()
		interruptMu.Lock()
		delete(interruptCleanups, key)
		interruptMu.Unlock()
	})
}

// TestMain turns the agent-update check and the run's own tmux session off for every run the suite launches,
// unless the caller set them: the suite drives runs through its own ptys and tmux sessions.
func TestMain(m *testing.M) {
	interrupt := make(chan os.Signal, 1)
	interrupted := make(chan struct{})
	signal.Notify(interrupt, os.Interrupt)
	go func() {
		<-interrupt
		interruptMu.Lock()
		interrupting = true
		cleanups := maps.Clone(interruptCleanups)
		interruptMu.Unlock()
		for _, cleanup := range cleanups {
			cleanup()
		}
		close(interrupted)
		os.Exit(130)
	}()
	for k, v := range map[string]string{agentupdate.EnvSwitch: "0", "PROVEO_RUN_TMUX": "off"} {
		if _, set := os.LookupEnv(k); !set {
			_ = os.Setenv(k, v)
		}
		schedule.TmuxEnv = append(schedule.TmuxEnv, k+"="+os.Getenv(k))
	}
	code := m.Run()
	interruptMu.Lock()
	if interrupting {
		interruptMu.Unlock()
		<-interrupted
		os.Exit(130)
	}
	os.Exit(code)
}
