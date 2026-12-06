//go:build e2e

// SPEC: _spec/internal/sbx/clipboard-bridge.puml
package e2e

import (
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/proveo-ca/proveo/internal/sbx"
)

func TestCodexClipboardOnHostDesktop(t *testing.T) {
	const optIn = "PROVEO_CODEX_CLIPBOARD_TEST"
	if os.Getenv(optIn) != "1" {
		t.Skip("set " + optIn + "=1 in a dedicated graphical session; this test replaces its clipboard")
	}
	failSkipsWhenOptedIn(t, optIn)
	requireHarness(t, "codex")

	switch runtime.GOOS {
	case "linux":
		if os.Getenv("WAYLAND_DISPLAY") == "" {
			t.Skip("the Linux clipboard test needs a Wayland desktop")
		}
		for _, tool := range []string{"wl-copy", "wl-paste"} {
			if _, err := exec.LookPath(tool); err != nil {
				t.Skipf("%s is required on the host", tool)
			}
		}
	case "darwin":
	default:
		t.Skipf("no clipboard fixture for %s", runtime.GOOS)
	}

	hostSettings := sbx.SettingGetter(sbx.Binary)
	for _, setting := range []string{"clipboard.textCopy", sbx.ImagePasteSetting} {
		if value, err := hostSettings(setting); err != nil || value != "true" {
			t.Fatalf("enable %s in the host sbx settings (reported %q, %v)", setting, value, err)
		}
	}

	key := hostEnvValue(t, "OPENAI_API_KEY")
	if key == "" {
		openAI := sbx.StoreEntries()["openai"]
		if !openAI.APIKey && !openAI.OAuth {
			t.Skip("set OPENAI_API_KEY or sign in to OpenAI through sbx for the headed Codex fixture")
		}
	}
	t.Setenv("OPENAI_API_KEY", key)
	home, work := t.TempDir(), t.TempDir()
	seedCodexRollout(t, home)
	k := launchKit(t, buildProveo(t), "codex", work, []string{"PROVEO_HOME=" + home}, "resume", recoveryThread)
	const copied = "Staged history is readable."
	if screen, err := k.sess.WaitFor(copied, 45*time.Second); err != nil {
		t.Fatalf("Codex did not show the fixture conversation: %v\n%s", err, tail(screen, 30))
	}

	writeText, readText := []string{"wl-copy", "--type", "text/plain"}, []string{"wl-paste", "--no-newline"}
	if runtime.GOOS == "darwin" {
		writeText, readText = []string{"pbcopy"}, []string{"pbpaste"}
	}
	hostCommand := func(input string, args ...string) {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, args[0], args[1:]...)
		cmd.Stdin = strings.NewReader(input)
		if err := cmd.Run(); err != nil {
			t.Fatalf("%s: %v", args[0], err)
		}
	}
	hostText := func() (string, error) {
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, readText[0], readText[1:]...).Output()
		return strings.TrimSpace(string(out)), err
	}
	const pasted = "proveo-host-clipboard-paste"
	hostCommand(pasted, writeText...)
	if err := k.sess.SendText("/copy"); err != nil {
		t.Fatal(err)
	}
	if err := k.sess.Enter(); err != nil {
		t.Fatal(err)
	}
	if !waitUntil(15*time.Second, func() bool {
		got, err := hostText()
		return err == nil && got == copied
	}) {
		t.Fatal("Codex /copy did not put the fixture answer on the host clipboard")
	}

	hostCommand(pasted, writeText...)
	hostValue, err := hostText()
	if err != nil || hostValue != pasted {
		t.Fatalf("read host text fixture: %v", err)
	}
	buffer := k.sess.Name + "-clipboard"
	hostCommand(hostValue, "tmux", "load-buffer", "-b", buffer, "-")
	t.Cleanup(func() { _ = exec.Command("tmux", "delete-buffer", "-b", buffer).Run() })
	hostCommand("", "tmux", "paste-buffer", "-p", "-d", "-b", buffer, "-t", k.sess.Name)
	if screen, err := k.sess.WaitFor(pasted, 10*time.Second); err != nil {
		t.Fatalf("Codex did not receive terminal text paste: %v\n%s", err, tail(screen, 20))
	}

	path := filepath.Join(t.TempDir(), "clipboard.png")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	px := image.NewRGBA(image.Rect(0, 0, 32, 32))
	px.Set(0, 0, color.RGBA{R: 255, A: 255})
	err = png.Encode(file, px)
	closeErr := file.Close()
	if err != nil || closeErr != nil {
		t.Fatalf("write PNG fixture: %v %v", err, closeErr)
	}
	if runtime.GOOS == "darwin" {
		hostCommand("", "osascript", "-e", "on run argv", "-e",
			"set the clipboard to (read (POSIX file (item 1 of argv)) as «class PNGf»)", "-e", "end run", path)
	} else {
		hostCommand(string(mustRead(t, path)), "wl-copy", "--type", "image/png")
	}
	if err := k.sess.SendKeys("C-v"); err != nil {
		t.Fatal(err)
	}
	if screen, err := k.sess.WaitFor("[Image #1]", 15*time.Second); err != nil {
		t.Fatalf("Codex did not paste the host image: %v\n%s", err, tail(screen, 25))
	}
}
