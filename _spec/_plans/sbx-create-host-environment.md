# Preserve the host environment when Proveo creates a sandbox

Follow the [kit image source contract](../internal/sbx/kit-image-source.puml).
Start `sbx create` with the host environment, then apply forwarded values and
the workload's buildx override.

## Host verification ticket (draft)

Run from the branch checkout on a host with Docker Sandboxes and the Codex
image. The host must have room for one more sandbox after its existing disk
reservations. The test must pass without skipping.

```bash
mkdir -p "$HOME/.cache/proveo-e2e" &&
  TMPDIR="$HOME/.cache/proveo-e2e" \
    go test -tags=e2e ./e2e \
    -run '^TestCodexAdhocCreatePreservesHostEnvironment$' -count=1 -v
```

The subprocess regression failed on the merge base and passed with the fix.
`go vet` passed. The live test compiled in the guest and skipped because `sbx`
was unavailable.

The first host run reached disk admission and exited 75 before `sbx create`.
The `/tmp` filesystem had 19.3 GiB available. An existing sandbox held a 24 GiB
reservation. The command above puts the fixture's temporary state under the
host's home cache.

The broader checks also reported failures on the merge base:
`TestSandboxPlanGolden`, `TestWorkspaceTrustMergesUpstreamsFlagsIntoTheRestoredClaudeJSON`,
`TestEveryProveoVariableIsRegistered`, `TestToolPathKeepsTheGoModuleCacheWritable`,
and `TestE2EIsTheOneE2ETask`.
