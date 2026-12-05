# Claude Code unattended credential readiness

Apply the [Claude Code credential readiness plan](claude-unattended-credential-readiness.puml).

1. Keep consent under sbx during interactive creation. Check approved Anthropic API-key domains before unattended brokered creation.
2. Use the public forwarding route for runs that bring their own credential or start with an empty environment.
3. Verify the Android choice form, Ctrl+C, and selected credential paths in disposable sandboxes.

The stubbed create tests and static checks ran locally. Live Android, Ctrl+C, and Anthropic authentication checks require a host with a working sbx runtime and the prerequisites reported by each test.
