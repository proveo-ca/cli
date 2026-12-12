# Investigate Codex initial prompt delivery

Reproduce the failure to deliver the opening prompt to Codex through the affected entry point. Use a disposable task and a harmless prompt with a unique marker.

1. Capture the launch command or dashboard action, Proveo version, Codex pin, image, sbx version and sanitized terminal transcript. Compare an attended queued task, a scheduled task and direct Codex invocation as applicable.
2. For queued and scheduled runs, trace the file from queue capture through `internal/schedule/runner.go`. Check prompt transformation, Codex readiness detection, tmux input, submission and acknowledgment separately. For a direct run, inspect how the CLI arguments reach `defs/codex/entrypoint.sh`.
3. Identify the first point where the prompt is dropped, altered, left in the composer or sent twice. Check slow startup and reattach around that point. Compare text against the existing formatting contract for the affected mode.
4. Add a focused regression check for the confirmed cause and extend `e2e/codex_launch_test.go` or the relevant dashboard tmux test. Verify that the pinned Codex receives the expected first user message exactly once, including after slow readiness or reattach where applicable. Use the native transcript or a harness acknowledgment that distinguishes submission from composer echo.

Done when the failing entry point has a reproducible case and verified first-turn delivery on the affected Codex build.
