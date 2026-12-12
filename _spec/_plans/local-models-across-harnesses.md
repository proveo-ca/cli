# Verify local model choices across harnesses

Determine whether each harness that offers a local model actually uses the selected model through the host's Ollama. On the current baseline, `internal/run/model_row.go` excludes Cursor and Pi from Proveo's local model adapter. Verify that the form and explicit flag agree on those exclusions.

1. Inventory the local-model row, remembered selection, automatic selection and explicit `--local-model` behavior for every registered harness. Cover Hermes TUI and Desktop where supported.
2. For each harness that offers local models, select a small installed model through the real run form in a disposable workspace. Repeat with the explicit flag and with a missing or unreachable endpoint. Record the harness and image versions, sbx version, host platform, Ollama version and selected tag.
3. Trace the selection through `internal/run`, the workload assembled by `internal/backend/sandbox` and the harness launch configuration. Check the actual guest-to-host endpoint and model ID against the [host inference contract](../internal/sbx/host-inference.puml).
4. Submit one harmless prompt per supported path. Correlate the response with an Ollama-side request for the exact selected model. Exclude hosted-provider fallback from the probe. Treat menu visibility, an environment variable and an endpoint health check as separate observations.
5. Persist a regression test for any mismatch between what the picker offers and what the harness can use. Record unsupported or blocked cases with the exact diagnostic or missing prerequisite.

Done when every harness has a recorded outcome for picker visibility, flag handling, and verified inference or the reason inference could not be verified.
