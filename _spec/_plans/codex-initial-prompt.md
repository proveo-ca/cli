# Investigate Codex initial prompt delivery

Reproduce the failure to deliver the opening prompt to Codex through the affected entry point. Use a disposable task and a harmless prompt with a unique marker.

1. Capture the launch command or dashboard action, Proveo version, Codex pin, image, sbx version and sanitized terminal transcript. Compare an attended queued task, a scheduled task and direct Codex invocation as applicable.
2. For queued and scheduled runs, trace the file from queue capture through `internal/schedule/runner.go`. Check prompt transformation, Codex readiness detection, tmux input, submission and acknowledgment separately. For a direct run, inspect how the CLI arguments reach `defs/codex/entrypoint.sh`.
3. Identify the first point where the prompt is dropped, altered, left in the composer or sent twice. Check slow startup and reattach around that point. Compare text against the existing formatting contract for the affected mode.
4. Add a focused regression check for the confirmed cause and extend `e2e/codex_launch_test.go` or the relevant dashboard tmux test. Verify that the pinned Codex receives the expected first user message exactly once, including after slow readiness or reattach where applicable. Use the native transcript or a harness acknowledgment that distinguishes submission from composer echo.

Done when the failing entry point has a reproducible case and verified first-turn delivery on the affected Codex build.

## Recorded dashboard run

The capture `/tmp/codex-autoupdate-initial-prompt.webm` shows the attended dashboard path at Proveo checkout `615a17a8`. FFmpeg decoded the 68-second recording.

| Time | Evidence |
| --- | --- |
| 00:05 | The “Verify local model choices across harnesses” task card contains a populated opening prompt. |
| 00:47 | Proveo reports `proveo/codex:latest (local build)`, builds a derived sbx workload, and marks the image ready. |
| 00:59–01:08 | Codex 0.175.0 shows an empty composer before and after the folder-trust screen. The final view contains no first user message. |
| 01:05 | Codex advertises 0.177.3 through `npm install -g @openai/codex`. The recorded Proveo launch shows no image update offer. |

The recording does not identify the exact sbx patch version. Use the reported v0.54 series for reproduction and record the installed patch.

## Source findings

- The dashboard snapshots the prompt in `dashboard-jobs/<id>/prompt`. The scheduler launches `proveo run codex --yes --new` with task flags and `PROVEO_SCHEDULE=1`. The attended watcher reads the file and flattens whitespace before sending it through tmux. See [job snapshot](../../internal/schedule/dashboard_job.go), [runner](../../internal/schedule/runner.go), and [tmux input](../../internal/schedule/tmux.go).
- The scheduler waits for `❯`. Both inspected Codex releases render `›` in the composer. [Inference] Based on the tagged renderer and the recorded pane, the watcher likely remained in readiness polling before `SendText`. A glyph-only replacement would still leave startup drafts and dialogs to distinguish from the active composer. The recording does not contain the watcher trace or a native transcript. [0.175.0 renderer](https://github.com/openai/codex/blob/rust-v0.175.0/codex-rs/tui/src/bottom_pane/chat_composer.rs#L4984) · [0.177.3 renderer](https://github.com/openai/codex/blob/rust-v0.177.3/codex-rs/tui/src/bottom_pane/chat_composer.rs#L4993)
- Proveo uses the resolved host image as the base for its v3 workload. It merges vendored kit capabilities and uses the selected image's build-time Codex pin. Image availability preflight can reuse the local image. A separate update check can still pull a newer published image or build a versioned overlay. `PROVEO_SCHEDULE=1` suppresses the interactive offer. When the checker has an offer and receives no answer, it can emit a warning. The capture does not establish the checker's inputs or cached state. [Workload assembly](../../internal/backend/sandbox/sandbox.go) · [Agent update specification](../_devops/agent-update-prompt.puml) · [Provisioning](../../cmd/proveo/provision.go) · [Docker sbx v0.54.0](https://github.com/docker/sbx-releases/releases/tag/v0.54.0)
- Codex's startup update check has its own settings and cache. Both examined versions skip the interactive startup update modal when supplied a nonempty positional prompt. That native argument is a direct-launch control for the delivery test. The recorded dashboard path sends its prompt through tmux. [0.175.0 startup](https://github.com/openai/codex/blob/rust-v0.175.0/codex-rs/tui/src/lib.rs#L1279) · [0.177.3 startup](https://github.com/openai/codex/blob/rust-v0.177.3/codex-rs/tui/src/lib.rs#L1281)

## Verification to close

- Capture the watcher timeline around startup draft, folder trust, composer readiness, and send/submit. Confirm that a unique marker arrives exactly once in the native Codex transcript after slow startup and reattach.
- Exercise the same marker through scheduled delivery and a direct positional Codex launch. Preserve the formatting contract of each entry point.
- Compare direct and dashboard-queued image checks using the same local image, published image metadata, upstream release, and update settings. Record which release actually launches and any warning or offer.
- Existing scheduler and provisioning tests passed. The live launch test checks composer readiness only. This environment could not run that test because `sbx` was absent from `PATH`.

## Dashboard update decision

An attended dashboard job with an actionable Proveo image update must surface the offer in its attached terminal and wait for the operator's choice before launching Codex. Keep the opening prompt pending until the decision completes and Codex is ready. Honor the existing explicit auto-update and disable settings.

A scheduled job must continue unattended. Retain the existing configured update policy and warning behavior. Distinguish the two paths by the job's attendance mode because both currently set `PROVEO_SCHEDULE=1`.

Verify that the dashboard offer requires an answer, survives detach and reattach, and settles the image before the opening prompt is submitted exactly once. Verify that a scheduled job facing the same available release never waits for terminal input.

## Live E2E follow-up

- On sbx v0.54.0, the three Claude Code targets displayed the submitted prompt and rejected the turn for missing login. Their report acknowledgments remain open.
- Codex and Codex Browser on 0.175.0 displayed the complete opening prompt inside the composer after readiness and trust. The test timed out while the prompt was still in the composer. [Inference] The literal keystroke burst likely consumed the immediately following Enter. The runner now uses tmux bracketed paste before submitting Codex input.
- The 45-minute suite deadline expired during Cursor. The suite now defaults to three minutes per image for the acknowledgment wait. Verify live submission and acknowledgment again with the revised runner.
