# Cursor continuity and startup diagnostics

[Plan and verification targets](cursor-continuity-and-startup-diagnostics.puml)

The launch and teardown paths retain the sandbox for native resume. A changed
launch receipt stops before replacement and tells the operator which settings
differ. The native database format stays outside the portable checkpoint
contract until a session resumes successfully in a fresh sbx VM.

Startup failures record the image, detected sbx version, status, and phase in
the run log. The E2E kit driver reads these fields from the test's private
Proveo home. Tests assert that raw child output stays out of the added evidence.
