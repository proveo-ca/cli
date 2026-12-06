# SPEC: _spec/defs/codex/codex-topology.puml, _spec/defs/codex/codex-paradigm.puml, _spec/_devops/image-lineage-and-publish.puml
ARG BASE_IMAGE=proveo/base-node:latest

# proveo-entrypoint is inherited from proveo/base-node (built once in defs/base).
FROM ${BASE_IMAGE}

ARG USER_ID=1000
ARG USER_NAME=codex

# Create or reuse the non-root user with specific UID/GID
RUN if getent passwd "${USER_ID}" >/dev/null; then \
      existing_user="$(getent passwd "${USER_ID}" | cut -d: -f1)"; \
      existing_group="$(getent group "${USER_ID}" | cut -d: -f1)"; \
      if [ "${existing_group}" != "${USER_NAME}" ]; then \
        groupmod -n "${USER_NAME}" "${existing_group}"; \
      fi; \
      if [ "${existing_user}" != "${USER_NAME}" ]; then \
        usermod -l "${USER_NAME}" -d "/home/${USER_NAME}" -m "${existing_user}"; \
      fi; \
      usermod -s /bin/bash "${USER_NAME}"; \
    else \
      groupadd -g "${USER_ID}" "${USER_NAME}" && \
      useradd -m -u "${USER_ID}" -g "${USER_ID}" -s /bin/bash "${USER_NAME}"; \
    fi

# /home/agent is the REAL home (sbx mounts kit volumes under it); /home/${USER_NAME} is an alias.
RUN usermod -d /home/agent -m "${USER_NAME}" \
 && if ! getent group agent >/dev/null; then groupadd -o -g "${USER_ID}" agent; fi \
 && if ! getent passwd agent >/dev/null; then \
      useradd -o -u "${USER_ID}" -g "${USER_ID}" -M -d /home/agent -s /bin/bash agent; \
    fi \
 && { [ -e "/home/${USER_NAME}" ] || ln -s /home/agent "/home/${USER_NAME}"; } \
 && chown -R "${USER_ID}:${USER_ID}" /home/agent

# ── Docker-in-sandbox ───────────────────────────────────────────────────────
# sbx decides whether to start a daemon from an IMAGE LABEL —
# `com.docker.sandboxes.start-docker`, which its own templates carry. Without the
# label sbx records `dind: false` at container creation and never starts one.
RUN groupadd -f docker \
 && usermod -aG docker "${USER_NAME}" \
 && usermod -aG docker agent
LABEL com.docker.sandboxes.start-docker="true"

# SPEC: _spec/_devops/agent-version-pin.puml
ARG CODEX_VERSION
RUN --mount=type=cache,id=proveo-codex-npm,target=/root/.npm,sharing=locked \
    test -n "${CODEX_VERSION}" \
      || { echo "CODEX_VERSION build-arg is required — 'mise run build codex' resolves it" >&2; exit 1; } \
    && npm install -g "@openai/codex@${CODEX_VERSION}" \
    && codex --version | grep -qF "${CODEX_VERSION}"

# Secure workspace. The workspace root is /app, the same as every other def;
# /workspace/data survives because --data-dir mounts there for EVERY harness.
RUN mkdir -p /app \
    && mkdir -p /app/output \
    && mkdir -p /workspace/data \
    && mkdir -p /workspace/temp \
    && mkdir -p /home/agent/.codex \
    && mkdir -p /opt/codex/defaults \
    && chown -R ${USER_ID}:${USER_ID} /app /workspace /home/agent \
    && chmod 755 /workspace \
    && chmod 750 /app \
    && chmod 750 /workspace/data \
    && chmod 755 /app/output \
    && chmod 755 /workspace/temp

# Pre-baked defaults (config.toml). Seeded into $CODEX_HOME on first run by
# entrypoint.sh, or re-seeded when CODEX_RESEED=1.
COPY defs/codex/defaults/ /opt/codex/defaults/
COPY defs/subagents/ /opt/proveo/subagents/

# proveo house rules, installed as $CODEX_HOME/AGENTS.md (user level) by proveo_compose_house_rules.
COPY AGENTS.md /opt/proveo/AGENTS.md
COPY --chown=${USER_ID}:${USER_ID} packages/lib/entrypoint-lib.sh /entrypoint-lib.sh
COPY --chown=${USER_ID}:${USER_ID} packages/lib/proveo-seed /usr/local/bin/proveo-seed
COPY --chmod=0755 packages/lib/hooks/git-sync-turn.sh /opt/proveo/hooks/git-sync-turn.sh
COPY packages/lib/hooks/proveo-git-sync-turn.js /opt/proveo/hooks/proveo-git-sync-turn.js
COPY defs/codex/managed/requirements.toml /etc/codex/requirements.toml
COPY --chown=${USER_ID}:${USER_ID} defs/codex/entrypoint.sh /entrypoint.sh
COPY --chmod=0755 defs/codex/history-state.cjs /usr/local/bin/proveo-codex-history
COPY --chmod=0755 defs/codex/codex-with-clipboard /usr/local/lib/proveo/codex-bin/codex
RUN set -eu; \
    case "$(uname -m)" in \
      x86_64) bridge_arch=amd64; bridge_sha=062a6814730904dfb38f217a3e02766abf31bff53bc4e288a678321c40e97bb7 ;; \
      aarch64) bridge_arch=arm64; bridge_sha=220cb392f864538b905d6e08fad453b777b04762ccab7d8cdc97413f5820943a ;; \
      *) exit 1 ;; \
    esac; \
    bridge_path=/usr/local/lib/proveo/clipboard-bridge; \
    curl -fsSL --retry 3 -o "$bridge_path" "https://github.com/docker/clipboardbridge/releases/download/v0.3.1/clipboard-bridge-linux-${bridge_arch}"; \
    echo "$bridge_sha  $bridge_path" | sha256sum -c -; \
    chmod 0755 "$bridge_path"; \
    test "$("$bridge_path" --version)" = v0.3.1; \
    ln -s "$(command -v codex)" /usr/local/lib/proveo/codex-bin/codex-native
RUN chmod +x /entrypoint.sh /usr/local/bin/proveo-seed \
    && chmod 0755 /etc/codex && chmod 0644 /etc/codex/requirements.toml \
    && node --disable-warning=ExperimentalWarning -e 'if (typeof require("node:sqlite").backup !== "function") process.exit(1)'

# Default to the non-root build user; the wrapper overrides the runtime uid with
# `--user $(id -u):$(id -g)` (proveo-entrypoint prep adds the passwd entry for an arbitrary uid).
USER ${USER_NAME}
WORKDIR /app

# codex-specific env; the common floor (npm/rlimit/corepack) is in proveo/base.
# NODE_ENV and CODEX_HOME are deliberately not baked.
ENV YAMA_PTRACE_SCOPE=1 \
    PATH="/usr/local/lib/proveo/codex-bin:/usr/local/bin:${PATH}"

RUN codex --version | grep -qF "${CODEX_VERSION}"

LABEL security.non-root=true \
      security.hardened=true \
      security.version="1.0" \
      proveo.agent="@openai/codex" \
      proveo.agent.version="${CODEX_VERSION}"

HEALTHCHECK --interval=30s --timeout=10s --retries=3 \
  CMD codex --version >/dev/null 2>&1 || exit 1

# Security: dumb-init for proper signal handling and process reaping
ENTRYPOINT ["dumb-init", "--", "/entrypoint.sh"]
