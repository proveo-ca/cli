# SPEC: _spec/defs/pi/pi-harness.puml, _spec/_devops/agent-version-pin.puml
ARG BASE_IMAGE=proveo/base-node:latest
FROM ${BASE_IMAGE}

ARG PI_VERSION
RUN --mount=type=cache,id=proveo-pi-npm,target=/root/.npm,sharing=locked \
    test -n "${PI_VERSION}" \
    && npm install -g --ignore-scripts "@earendil-works/pi-coding-agent@${PI_VERSION}" \
    && test "$(pi --version)" = "${PI_VERSION}" \
    && install -d -o agent -g 1000 /workspace

COPY AGENTS.md /opt/proveo/AGENTS.md
COPY packages/lib/entrypoint-lib.sh /entrypoint-lib.sh
COPY --chmod=0755 packages/lib/proveo-seed /usr/local/bin/proveo-seed
COPY --chmod=0755 packages/lib/proveo-await-seed /usr/local/bin/proveo-await-seed
COPY --chmod=0755 packages/lib/hooks/git-sync-turn.sh /opt/proveo/hooks/git-sync-turn.sh
COPY defs/pi/git-sync-turn.mjs /opt/proveo/hooks/pi-git-sync-turn.mjs
COPY --chmod=0755 defs/pi/entrypoint.sh /entrypoint.sh

LABEL security.non-root=true \
      proveo.agent="@earendil-works/pi-coding-agent" \
      proveo.agent.version="${PI_VERSION}"

USER agent
ENV HOME=/home/agent NODE_USE_ENV_PROXY=1
WORKDIR /workspace
ENTRYPOINT ["dumb-init", "--", "/entrypoint.sh"]
