# OpenCode engine removal

Follow the [engine removal history plan](opencode-engine-removal-history.puml).
Keep engines with a native store unless the operator explicitly authorizes
discard. The production presence check handles an empty store without creating
an export. Validate a history-only format before offering portable export.

OpenCode 2.4.5 exposes native JSON session export. Its session list covers
top-level sessions in the current project and defaults to 100 results.
Engine-wide removal needs verified coverage of child sessions and sessions
outside the current project before it can use that interface as its default.
