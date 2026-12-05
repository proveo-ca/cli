# OpenCode engine removal

Follow the [engine removal history plan](opencode-engine-removal-history.puml).
Keep engines with a native store unless the operator explicitly authorizes
discard. The production presence check handles an empty store without creating
an export. Validate a history-only format before offering portable export.
