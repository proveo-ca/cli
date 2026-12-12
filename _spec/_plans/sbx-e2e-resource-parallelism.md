# Run sbx E2E cases in parallel within host capacity

## Outcome

Let `mise run e2e` overlap independent live sbx cases when the host has room. Keep case selection, image resolution, and the selected sbx version consistent with the current runner. A one-slot host runs sequentially. If a host cannot admit even one case, report the limiting resource before launching the matrix.

Start with `TestDashboardOpeningPromptAcrossHarnessImagesOnSbx`. The 11-image matrix ran sequentially, and five eight-minute waits used most of the 45-minute suite deadline. A separate run hit the retained-state filesystem limit under `/tmp` before creating a VM. Both results inform the design. Parallelism still needs live measurement.

## Existing tools and limits

| Tool | What it contributes |
| --- | --- |
| Proveo admission and sbx inventory | `CheckAdmission` and the lease ledger already reconcile held sandboxes. `DiskCapacity` measures sbx storage, retained state and the configured disk pool. `HostTelemetry` supplies host CPU and RAM observations. Use these as inputs to the test coordinator and retain runtime admission at VM creation. |
| Docker Sandboxes | A local daemon owns microVM lifecycle, storage and credentials. Read the daemon's configured reservations and use its inventory to verify cleanup. An open upstream report documents a shared socket alias collision when running several daemons with different roots on macOS. Keep the pilot on one daemon. |
| tmux | A private socket per case isolates sessions, buffers and `wait-for` channels. `-L` selects a named socket and `-S` selects an explicit path. The existing test sets `TMUX_TMPDIR` under a short path. The detached Proveo watcher must inherit the same socket location as its launcher. |
| Go test | `t.Parallel` and `-parallel` limit concurrency inside a test binary. This matrix uses `t.Setenv`, which cannot run in a parallel test or under a parallel ancestor. Separate processes let each case keep its environment and preserve Go test JSON events. |
| GNU Parallel | It offers job count, load and memory controls. Its documented memory-pressure behavior can terminate and requeue a job. Keep VM admission and cleanup in the Go harness so it can account for live reservations and carry test diagnostics across teardown. |

Sources: [Proveo capacity](../../internal/sbx/capacity.go), [Proveo admission](../../internal/backend/sandbox/admission.go), [E2E task runner](../../internal/maintain/e2e.go), [Docker Sandboxes architecture](https://docs.docker.com/ai/sandboxes/architecture/), [sbx v0.54.0](https://github.com/docker/sbx-releases/releases/tag/v0.54.0), [daemon socket issue](https://github.com/docker/sbx-releases/issues/972), [tmux manual](https://man7.org/linux/man-pages/man1/tmux.1.html), [Go testing](https://pkg.go.dev/testing#T.Setenv), [GNU Parallel manual](https://www.gnu.org/software/parallel/parallel.html).

## Implementation sequence

1. **Measure and classify.** Record create, seed, assertion and teardown times for each pilot image. Record the actual assigned VM CPU and memory, the peak host load and available memory, and free bytes on both storage paths. Classify each case by its maximum simultaneous VM count and shared resources. Keep capacity stress, host clipboard, global sbx settings and other host-wide mutations exclusive. Check cold toolchain contention before enabling parallel seed-heavy cases. The seed readiness suite documents a shared install lock that already forced serialization.
2. **Compute admission per case.** Sample the selected daemon and the actual fixture path, including an overridden `TMPDIR`. Bound the next launch by disk, RAM, CPU and the operator's worker ceiling. Apply disk reservations and policy caps with the same semantics as runtime admission. Distinguish pending test launches from leases already visible in the ledger so each VM counts once. Use available RAM and the configured VM allotment with measured host headroom. Use effective CPU availability with measured saturation. Derive defaults from the pilot and start serially when CPU or RAM telemetry is unavailable. Preserve the runtime admission refusal when disk or inventory cannot be verified.
3. **Isolate workers.** Build the test binary and resolve images once. Dispatch the selected image cases as separate processes through the existing `mise run e2e` path. Give each worker a private Proveo home, retained-state directory, workspace, logs, tmux socket and sandbox identity. Preserve the host credential broker and the selected sbx binary. Keep a single coordinator for the first rollout and retain the existing host-wide disk ledger across separate invocations. Verify independent suite invocations before promising a shared CPU or RAM limit across processes.
4. **Tie a slot to lifecycle.** Acquire a slot before launching. Recheck capacity when another case completes, a launch is refused, or inventory changes. Wait with a bounded admission deadline when another owned test is releasing resources. Start the assertion clock after admission. Release a slot only after the case has exited and cleanup has verified that its sandbox was removed or that its remaining reservation is accounted for. On interruption, cancel owned workers and clean up by recorded sandbox identity. Include queue wait, assertion and cleanup separately in failure output. Preserve the existing image gate and strict handling of skips.
5. **Roll out from the pilot.** Compare the same image pins and sbx version with one slot and with adaptive concurrency. Require the same selected cases and outcomes. Expand to other live sbx tests only after checking their ownership, port allocation, credentials and shared toolchain behavior. Keep the regression checks in the [testing strategy](../tests/testing-strategy.puml) and link admission behavior to the [resource queue spec](../internal/schedule/resource-queue.puml).

## Acceptance

| Verification | Expected result |
| --- | --- |
| Capacity fixtures for disk, memory, CPU and multi-VM cases | The tightest resource determines which cases can launch. Moving retained state to a roomier mount changes the decision only when that mount was limiting. |
| Existing sandbox, pending launch, and runtime lease overlap | The coordinator counts each reservation once and leaves unrelated sandboxes alone. |
| Two simultaneous tmux workers | Each watcher uses only its own socket, pane, prompt and acknowledgment. Cleanup of one worker leaves the other live. |
| Failed launch, interrupted run, and failed cleanup | The report identifies the stage. Pending work waits or ends within its budget. Remaining leases stay accounted for. |
| Ample host, constrained host, and unavailable telemetry | Independent cases overlap on the ample host. The constrained host runs serially or reports one admission blocker. Missing telemetry follows the documented fallback. |
| Live sbx matrix | Compare serial and adaptive runs with the same images. Record peak active VMs, elapsed time and per-case results. Confirm that a failed case does not consume the entire suite deadline. |

Persist coordinator unit tests, a two-worker tmux fixture, and a live sbx acceptance run on a host with enough capacity. Record the exact sbx patch and any untested platform.

## Pilot implementation and live evidence

The opening-prompt matrix now submits all selected images to a single private Proveo queue. It runs the production dispatcher on the host's existing sbx daemon. Each parallel subtest owns its workspace, tmux session and report directory. The private tmux server is shared by the dispatcher and its watchers.

The pilot uses the existing disk admission and retry policy. CPU and RAM admission remain future work if the production queue gains those controls. The test waits for sandbox creation before imposing its separate acknowledgment deadline. Cleanup drops the queue entry and locates test-owned sandboxes by their disposable workspace, which also covers instance names without the legacy prefix.

The supplied sbx v0.54.0 run showed the Claude Code prompt submitted before an authentication rejection. The remaining ten images were blocked before launch. The host had roughly 248 GiB free at sbx storage, with 240 GiB reserved and 24 GiB required for another sandbox. A queue can wait for a reservation to clear. It cannot admit another VM while that shortfall persists. Existing sandboxes from earlier runs require separate ownership and cleanup review.

The next live run passed the Codex and Codex Browser acknowledgment checks. All three Claude Code variants submitted their prompt and then hit a login blocker. Cursor and Cursor Browser reached an empty arrow composer. Hermes stayed on the first-run metrics dialog. OpenCode, OpenCode Browser and Pi did not reach verified sandbox creation before the three-minute admission cutoff.

The matrix now allows up to 12 minutes for queued creation and retains the separate three-minute acknowledgment default. It reports the last observed queue state and reason. The Hermes test accepts the explicitly selected “No thanks” option when shown. Cursor and Cursor Browser recognize the observed arrow composer. Live verification of those changes remains open.

The 12-minute admission window let all 11 images reach sandbox creation. Cursor and Cursor Browser passed. Codex and Codex Browser showed the prompt in the conversation and stayed in a working turn through the acknowledgment deadline. Claude Code variants submitted and hit authentication. Hermes declined telemetry and then waited for an inference provider. Pi and both OpenCode variants showed idle composers without the generic readiness marker. One case still hit a busy queue during cleanup.

The scheduler now recognizes the OpenCode placeholder and Pi context footer. Hermes provider setup reports a blocked test immediately. Each dispatcher pass shares a fresh disk admission result for jobs that need a new sandbox, and VM creation still takes its own lease.
