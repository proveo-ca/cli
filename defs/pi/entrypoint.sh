#!/usr/bin/env bash
# SPEC: _spec/defs/pi/pi-harness.puml
set -e

# shellcheck source=/dev/null
source /entrypoint-lib.sh
set_working_directory "$PWD"
if [[ -z "${SANDBOX_NAME:-}${SANDBOX_ID:-}${SANDBOX_VM_ID:-}" ]]; then
  proveo_seed pi
fi
if [[ -n "${PROVEO_SEED_ONLY:-}" ]]; then
  exit 0
fi

cd "$(proveo-await-seed --cwd)"
bridge_google_keys
bridge_git_identity
proveo-entrypoint prep || true
ensure_git_safe_directory "$(pwd)"
ensure_github_git_transport
scope_git_worktree "$(pwd)"

extensions=()
if proveo_env_enabled PROVEO_GIT_SYNC on; then
  extensions=(--extension /opt/proveo/hooks/pi-git-sync-turn.mjs)
fi
exec proveo-await-seed pi "${extensions[@]}" "$@"
