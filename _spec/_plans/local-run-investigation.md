# Investigate the reported local run

## Reproduction input pending

The report ends at “a local run on”. Capture what follows, the exact command or UI action, and the observed versus expected result before choosing a harness, host or runtime for reproduction.

1. Record the Proveo version, launch mode, target, workspace, host OS and architecture. Capture sbx, image and model versions when they apply.
2. Reproduce the reported symptom in an isolated workspace with the same effective settings. Save the exit status, timestamps and sanitized terminal output.
3. Compare with a working control that differs in one relevant setting. Use the run log and observed process state to locate the first failing stage.
4. Record the cause, or name the missing prerequisite that blocks reproduction. If the cause is in Proveo, add a focused regression check at the failing boundary.

Done when the specified run has a reproducible case, a verified cause and a recorded outcome on the affected setup.
