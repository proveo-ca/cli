# Claude Code unattended credential readiness

Apply the [Claude Code credential readiness plan](claude-unattended-credential-readiness.puml).

1. Keep consent under sbx during interactive creation. Check approved Anthropic API-key domains before unattended brokered creation.
2. Prefer SBX Anthropic OAuth for brokered Claude Code and SBX OpenAI OAuth for brokered OpenCode. Keep API-key approval checks on key-only runs and preserve explicit forwarding.
3. Treat `--yes` as unattended for both creation paths.
4. Verify Ctrl+C and selected credential paths in disposable sandboxes. Run the Android choice form for Claude Code and OpenCode under `PROVEO_ANDROID_FORM_TEST=1` when an emulator host is available.

The stubbed create tests and static checks ran locally. Live Android, Ctrl+C, and Anthropic authentication checks require a host with a working sbx runtime and the prerequisites reported by each test.
