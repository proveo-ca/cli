// SPEC: _spec/internal/sbx/clipboard-bridge.puml
package contract_test

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/creack/pty"
)

func TestCodexClipboardBridgeUsesItsOwnAttachSocket(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is unavailable")
	}
	prefix := t.TempDir()
	shim := filepath.Join(prefix, "lib", "proveo", "codex-bin", "codex")
	bridge := filepath.Join(prefix, "lib", "proveo", "clipboard-bridge")
	native := filepath.Join(prefix, "share", "npm-global", "bin", "codex")
	shimBytes, err := os.ReadFile(filepath.Join(repoRoot(t), "defs", "codex", "codex-with-clipboard"))
	if err != nil {
		t.Fatal(err)
	}
	for path, body := range map[string]string{
		shim: string(shimBytes),
		bridge: `#!/usr/bin/env node
const server = require('node:net').createServer();
process.on('SIGTERM', () => server.close());
if (process.env.SBX_HOST_SESSION_ID !== 'fixture-attach') process.exit(2);
server.listen(process.env.WAYLAND_DISPLAY);
`,
		native: `#!/bin/sh
printf 'socket=%s\narguments=%s\n' "$WAYLAND_DISPLAY" "$*"
exit 7
`,
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(native, filepath.Join(filepath.Dir(shim), "codex-native")); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, session, arg, initialSocket string
		wantPrivate                       bool
	}{
		{"attached TUI", "fixture-attach", "resume", "wayland-0", true},
		{"attached TUI without a guest Wayland socket", "fixture-attach", "resume", "", true},
		{"unattached TUI", "", "resume", "wayland-0", false},
		{"attached utility", "fixture-attach", "--version", "wayland-0", false},
		{"configured exec", "fixture-attach", "-c key=value exec", "wayland-0", false},
		{"configured resume", "fixture-attach", "-c exec resume", "wayland-0", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := exec.CommandContext(t.Context(), shim, strings.Fields(tc.arg)...)
			cmd.Env = append(os.Environ(), "SBX_HOST_SESSION_ID="+tc.session, "WAYLAND_DISPLAY="+tc.initialSocket)
			terminal, err := pty.Start(cmd)
			if err != nil {
				t.Fatal(err)
			}
			defer terminal.Close()
			data, _ := io.ReadAll(terminal)
			var exit *exec.ExitError
			if err := cmd.Wait(); !errors.As(err, &exit) || exit.ExitCode() != 7 {
				t.Fatalf("native exit was lost: %v\n%s", err, data)
			}
			out := strings.ReplaceAll(string(data), "\r", "")
			socketLine, args, _ := strings.Cut(out, "\n")
			socket, ok := strings.CutPrefix(socketLine, "socket=")
			if !ok || !strings.Contains(args, "arguments="+tc.arg+"\n") {
				t.Fatalf("native invocation output: %q", out)
			}
			if tc.wantPrivate && (!strings.HasPrefix(socket, "/tmp/proveo-codex-clipboard.") ||
				!strings.HasSuffix(socket, "/wayland")) {
				t.Fatalf("expected private attach socket, got %q", socket)
			}
			if !tc.wantPrivate && socket != tc.initialSocket {
				t.Fatalf("expected inherited socket, got %q", socket)
			}
			if tc.wantPrivate {
				deadline := time.Now().Add(3 * time.Second)
				for {
					_, err := os.Stat(filepath.Dir(socket))
					if os.IsNotExist(err) {
						break
					}
					if time.Now().After(deadline) {
						t.Fatalf("private socket directory survived: %v", err)
					}
					time.Sleep(20 * time.Millisecond)
				}
			}
		})
	}
}
