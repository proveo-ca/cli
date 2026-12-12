# Retire Proveo IDE SSH attach

## Outcome

Remove Proveo's supported SSH attach workflow for local sbx sandboxes. Remove the generated OpenSSH attach instructions, VS Code Remote SSH command, JetBrains Remote Development instructions and Toolbox link from every Proveo surface. Existing sbx and IDE settings remain under their respective owners. Users with edits in a sandbox can still recover them through the existing clone and retained-run workflows.

This plan treats Hermes Desktop as a separate product feature. It uses sbx SSH to reach its backend. Keep the SSH utilities and diagnostics it still requires. GitHub SSH authentication also has its own configuration and lifecycle.

## Implementation

1. Remove the live IDE row and detailed run-log links from `reportInterface` and `IDEAttachLines`. Keep the browser, published ports and interface facts that have other consumers.
2. Remove the post-exit IDE block from teardown for kept sandboxes. Remove IDE-only output roles and headings where they become unused. Trace the dashboard, schedule transcript summaries, print output, release docs and fixtures for the retired labels and links.
3. Move clone recovery instructions into the existing results or teardown path wherever IDE copy currently supplies the only recovery instructions. Preserve the distinction between guest clone and host checkout, the carried Git ref, pending recovery evidence and retained output paths.
4. Remove the IDE-only JetBrains Toolbox and VS Code link builders. Keep `SSHHost` and `SetupSSHArgs` where Hermes Desktop uses them. Update SSH readiness diagnostics so they name the remaining consumers.
5. Retire [the IDE attach spec](../internal/sbx/ide-attach.puml) and its coverage entry after moving any remaining clone recovery or Hermes Desktop contract to its owning spec. Update inbound references and remove obsolete tests and goldens. Replace the IDE attach E2E case with lifecycle coverage for the remaining behavior.

## Upgrade behavior

The upgrade removes Proveo's IDE integration and stops emitting new connection instructions. It leaves existing sbx-managed SSH configuration, host keys, editor profiles and sandboxes in place. Old log entries remain historical records. Release notes identify the retired integration and the existing recovery path for work in a retained clone.

## Acceptance

| Verification | Expected result |
| --- | --- |
| Run, print, dashboard, transcript and kept-exit output | No IDE attach row, setup hint, remote launch command or Toolbox link. |
| Disposable live and kept clone | Normal cleanup, retained artifacts and guest Git recovery still work. |
| Hermes Desktop | The existing gateway still starts and reaches its sandbox backend. |
| Terminal runs and GitHub SSH | Existing launch, attach and authentication paths keep working. |
| Upgrade with an existing sbx profile | User SSH configuration and IDE settings remain intact. |

Record the removal in the applicable PlantUML specs, update goldens and run focused Go tests, static analysis, and live sbx lifecycle checks. Mark any live check that cannot run as unverified.
