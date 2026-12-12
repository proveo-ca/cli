# Restore IDE SSH connections and clean up stale sandbox targets

## Scope

The operator reports broken IDE connections. [Unverified] The failing clients, aliases and first error are still unknown. Reproduce the failure before choosing a repair.

Cover local sbx connections from OpenSSH, VS Code Remote SSH, JetBrains Remote Development and Toolbox. Check Hermes Desktop for regressions because it uses the same host SSH setup. Follow the existing [IDE attach](../internal/sbx/ide-attach.puml), [host readiness](../internal/sbx/host-readiness.puml) and [workspace recovery](../internal/sbx/clone-workspace.puml) contracts.

## Diagnose before cleanup

1. Capture the sbx version, IDE version, exact launch link, sandbox name, VM ID, lifecycle state and expected guest workspace. Test with a disposable repository alongside one affected connection.
2. Check sbx inventory and `sbx diagnose`. Compare `ssh -G <name>.sbx` with the configuration the IDE actually uses. Record the effective user, proxy, host-key store and multiplexing settings. Check for an unmanaged `Host *.sbx` stanza shadowing the sbx include.
3. Open a bounded, non-interactive SSH session to the disposable VM. Verify the remote user and that a marker in the guest workspace matches the sandbox and expected clone. If SSH works, inspect the IDE connection log for its SSH binary, config override, server startup and guest path. Record the first failed step with sanitized evidence.
4. Compare fresh, kept and removed sandboxes. Check whether a rebuilt VM reuses an alias and whether an IDE still holds an old host key, connection or workspace entry. Test Toolbox installation eligibility separately from SSH transport because its link expects an installed remote IDE.

## Repair the confirmed failure

1. Use sbx's supported SSH setup path for generated configuration. Preview the changes and preserve user-authored SSH stanzas. If one shadows the generated include, show its file and line and obtain approval for the specific edit.
2. Reconcile stale connections against a successful sbx inventory and the saved VM identity. A missing or ambiguous inventory leaves the cleanup pending. Keep the connection for a live or retained sandbox. For a confirmed stale alias, preview the exact SSH socket, host-key entry or IDE record before removal. Verify a replacement host key through sbx before trusting it.
3. Verify the clone's Git refs and retained artifacts before proposing sandbox removal. Preserve unrelated IDE settings, SSH hosts, and credentials. Use targeted IDE reconnect and server repair actions only when the client evidence points there.
4. Update Proveo if reproduction identifies a defect in its generated link, lifecycle report or diagnostics. Make cleanup repeatable and recoverable after interruption. Keep a backup or rollback path for every edited host file.

## Acceptance

| Check | Expected result |
| --- | --- |
| OpenSSH and IDE connect to a fresh sandbox | Both reach the expected VM and remote workspace. In clone mode an IDE edit stays in the guest checkout. |
| Reattach to a kept sandbox | The IDE reconnects to the same VM and workspace. |
| Remove a disposable sandbox and reconcile | The stale target is reported for cleanup. Unrelated SSH and IDE state stays intact. Repeating cleanup makes no further changes. |
| Recreate a sandbox under the same alias | The client verifies the replacement identity and connects to the new VM. |
| Inventory unavailable or ownership unclear | The diagnostic identifies the blocker and preserves connection state. |
| Hermes Desktop and terminal runs | Hermes Desktop still reaches its remote backend. Terminal agent launch remains usable. |

Extend `e2e/ide_attach_test.go` for lifecycle and guest-workspace checks. Add focused tests around the confirmed failure and use an actual affected IDE for final reconnect acceptance. Record any IDE or platform that could not be tested.
