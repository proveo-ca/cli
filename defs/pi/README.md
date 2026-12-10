# Pi

Run [Pi](https://github.com/earendil-works/pi) inside a Proveo Docker Sandbox.

```sh
mise run build pi
proveo run pi
proveo run pi --continue
```

Proveo can broker API keys for OpenAI, Anthropic, and OpenRouter. You can also
use Pi's native `/login` where the provider supports it. Pi stores its settings
and transcripts under `$PROVEO_HOME/pi/agent` on the host. Use `--ls` for the
session picker or `--resume ID` to select a saved session.

Use `--model provider/model` for a configured Pi model and `--addon chrome` to
connect the sandbox's `agent-browser` to host Chrome.

See the [Pi workload spec](../../_spec/defs/pi/pi-harness.puml).
