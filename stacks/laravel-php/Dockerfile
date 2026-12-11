# The image of the stack laravel-php: every container of a project of this stack starts from it.
#
# For now it holds Mosaic's own script only. PHP, Composer, Node and the tools of a project come with the full stack.
FROM alpine:3.25.0@sha256:69447917796609cfd4bc55d0e4989e311549510ca3c5ee4eb768e25dce5f78bc

COPY --chmod=755 mosaic /usr/local/bin/mosaic
COPY lay /usr/local/share/mosaic/lay

WORKDIR /workspace
