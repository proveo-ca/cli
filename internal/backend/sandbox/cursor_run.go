// SPEC: _spec/_plans/cursor-continuity-and-startup-diagnostics.puml
package sandbox

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"

	"github.com/proveo-ca/proveo/internal/sbx"
	"github.com/proveo-ca/proveo/internal/ui"
)

const cursorRunEvidence = "cursor run evidence"

// ReportCursorFailure records bounded startup metadata without copying agent output.
func ReportCursorFailure(phase, image string, code int) {
	version := "unknown"
	if bin, err := exec.LookPath(sbx.Binary); err == nil {
		if got, err := sbx.VersionAt(bin); err == nil {
			version = got
		}
	}
	status := "1"
	if code > 0 {
		status = strconv.Itoa(code)
	}
	ui.Logf("%s: phase=%q exit=%s image=%q sbx=%s", cursorRunEvidence, phase, status, image, version)
}

func cursorFailurePhase(lines []string, fallback string) string {
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.ToLower(lines[i])
		if strings.Contains(line, "startup hook") &&
			(strings.Contains(line, "failed") || strings.Contains(line, "error:")) &&
			(strings.Contains(line, "proveo-seed") || strings.Contains(line, sbx.SeedBinary)) {
			return "seed"
		}
	}
	return fallback
}

func cursorCreateFailure(image string, err error, lines []string) error {
	phase := cursorFailurePhase(lines, stepCreate)
	code := exitCodeOf(err)
	ReportCursorFailure(phase, image, code)
	message := fmt.Errorf("cursor %s: %w", phase, err)
	if code > 0 {
		ui.Failf("%v", message)
		return errors.Join(message, ExitError{Code: code})
	}
	return message
}

const cursorHistoryDetail = "native Cursor history stays with this sandbox. Cross-sandbox resume has not been verified"

func (t *teardown) retainCursor(ctx context.Context) {
	name := t.cfg.Name
	if sbx.Gone(name) {
		gone(name, "native Cursor history is unavailable after sandbox removal").print()
		return
	}
	t.keepHome, t.kept = true, "it holds native Cursor history"
	item := Item{Ok: true, Text: name + " — retained for native Cursor resume",
		Detail: []string{cursorHistoryDetail}}
	if sbx.Running(name) {
		err := t.do(ctx, "stop Cursor sandbox", func() error {
			if t.in.Instance != nil {
				if err := t.in.Instance.checkVM(); err != nil {
					return err
				}
			}
			out, err := guestRunIn(ctx, sbx.StopArgs(name)...)
			if err != nil {
				return errors.New(failure(err, out))
			}
			return nil
		})
		if err != nil {
			item = Item{Warn: true, Text: name + " — retained after stop failed",
				Detail: []string{err.Error(), cursorHistoryDetail}}
		}
	}
	t.closeKept(item)
}
