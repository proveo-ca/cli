# Image Definitions

This directory contains Docker image definitions used by Proveo. A definition may be a coding harness, an experimental harness, or a non-harness utility image.

## Working Directory Principle

Every definition uses the effective working directory (`pwd`) as the default context for project-scoped behavior. Respect the workspace Proveo resolves from the invocation directory or an explicit `--input` or `--scope`. Entrypoints and wrappers preserve that directory when handing off to the agent or tool. In a linked-worktree clone, use the worktree Proveo prepares inside the guest.

Use `proveo run <target> --new --task <label>` for an independent instance from that directory. Use `--instance <id>` to select it again.

Declare explicit paths for build and installation steps, harness home, durable state, and managed tools. Treat image `WORKDIR` values as image defaults. Keep workspace identity and sandbox lifecycle in the shared runner. See the [sandbox instance lifecycle](../_spec/internal/sbx/instance-lifecycle.puml).

## Coding Harness Contract

A mature coding harness definition under `defs/<name>/` should expose, where applicable:

```txt
Dockerfile or Dockerfile.*
entrypoint.sh
help.sh, optional
README.md
sample config files
```

Its image suite lives outside the definition, at `internal/imagetest/<name>_test.go`.

Definition-local scripts are the preferred deterministic command surface:

- The build recipe (parent, pins, variants) is the def's row in `internal/imagebuild/targets.go`; `mise run build <target>` runs it.
- `proveo run <target>` runs the harness with the manifest's mounts and environment.
- `mise run test-images <target>` runs the fleet's suite line, `go run ./internal/maintain/fleet test <target>`, which runs `go test -tags=image -count=1 -v -run '^TestImage<Name>$' ./internal/imagetest/` for that def (a base has none). With no target, or `all`, it runs the whole image gate: a snapshot CDN stage, the installer suite, then every image suite in one process.
- `sbx exec -it <sandbox> bash` opens a shell in a running harness sandbox (`sbx ls` names it).

## Current Classification

No definition is considered mature yet; this project is still standardizing the contract.

- Candidate coding harnesses: `opencode`, `claudecode`, `codex`, `cursor`, `pi`
- Candidate general-purpose harness: `hermes` (native browser automation, not coding-focused)
- Non-harness base layers: `base`, `base-node`, `base-node-browser`

Non-harness base layers are not required to satisfy the coding harness contract.

## Package Boundary

Keep definitions under `defs/` until a stronger package boundary is justified. Shared code should move to `packages/` only when duplication warrants it.
