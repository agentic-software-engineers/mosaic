# The image of the stack plain: every container of a project of this stack starts from it.
#
# It holds Mosaic's own script, the coding agent and the proxy that guards the network. A project of this stack
# brings no tools of a program along.
FROM alpine:3.25.0@sha256:69447917796609cfd4bc55d0e4989e311549510ca3c5ee4eb768e25dce5f78bc

COPY --chmod=755 mosaic /usr/local/bin/mosaic
COPY proxy /etc/mosaic/proxy
# The settings Claude Code works with in a run: its model, no line about itself in a commit, and no service of
# the account.
COPY claude /etc/mosaic/claude

# bash, git, libgcc, libstdc++ and ripgrep are what Claude Code needs on Alpine, and curl loads its installer.
# tinyproxy is the proxy of the service proxy.
RUN apk add --no-cache bash curl git libgcc libstdc++ ripgrep tinyproxy

# Claude Code uses the ripgrep of the system on Alpine.
ENV USE_BUILTIN_RIPGREP=0

# The agent works as a user of its own, never as root. The code of a project lies in /workspace, which is its.
RUN adduser -D -u 1000 agent && mkdir /workspace && chown agent:agent /workspace
USER agent
ENV PATH=/home/agent/.local/bin:$PATH

# Claude Code, where its installer puts it.
RUN curl -fsSL https://claude.ai/install.sh | bash

WORKDIR /workspace
