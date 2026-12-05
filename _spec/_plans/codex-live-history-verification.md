# Codex launch and history verification

Follow the [live history verification plan](codex-live-history-verification.puml).
Use isolated sbx runs to exercise the production snapshot helper across guests.
Keep the failure artifact and original files available for diagnosis.

Verify [clipboard delivery](../internal/sbx/clipboard-bridge.puml) with the
host's `clipboard.textCopy` and `clipboard.imagePaste` settings enabled and
a headed Codex attach. Run the same test on a Wayland desktop and on macOS.
Use a dedicated graphical session because the test overwrites its clipboard.

```bash
PROVEO_CODEX_CLIPBOARD_TEST=1 mise run e2e --no-images --run TestCodexClipboardOnHostDesktop codex
```
