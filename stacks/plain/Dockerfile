# The image of the stack plain: every container of a project of this stack starts from it.
#
# It holds Mosaic's own script and the coding agent. A project of this stack brings no tools of a program along.
FROM alpine:3.25.0@sha256:69447917796609cfd4bc55d0e4989e311549510ca3c5ee4eb768e25dce5f78bc

# bash, git, libgcc, libstdc++ and ripgrep are what Claude Code needs on Alpine, and curl loads its installer.
RUN apk add --no-cache bash curl git libgcc libstdc++ ripgrep

# Claude Code uses the ripgrep of the system on Alpine.
ENV USE_BUILTIN_RIPGREP=0

# The agent works as a user of its own, never as root. /workspace is its, with a folder for the code of a project,
# one for the bundle that carries the code in, and one for the issue.
RUN adduser -D -u 1000 agent \
    && mkdir -p /workspace/build /workspace/bundle /workspace/issue \
    && chown -R agent:agent /workspace
USER agent
ENV PATH=/home/agent/.local/bin:$PATH

# Claude Code in one fixed version, where its installer puts it. The installer is loaded first and run then, so
# that a download that fails ends the build, and the last command proves that the agent is there: an image
# without it is never built. The line above the version tells Renovate where new versions are found.
#
# renovate: datasource=npm depName=@anthropic-ai/claude-code
ARG CLAUDE_CODE_VERSION=2.1.353
RUN curl -fsSL https://claude.ai/install.sh -o /tmp/install.sh \
    && bash /tmp/install.sh "$CLAUDE_CODE_VERSION" \
    && rm /tmp/install.sh \
    && claude --version

# Mosaic's own files come last: a change of them builds only these two layers anew, not the downloads above. They
# belong to root, whoever the user of the image is.
COPY --chmod=755 mosaic /usr/local/bin/mosaic
# The settings Claude Code works with in a run: its model, no line about itself in a commit, and no service of
# the account.
COPY claude /etc/mosaic/claude

WORKDIR /workspace/build
