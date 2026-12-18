# The image of the stack plain: every container of a project of this stack starts from it.
#
# It holds Mosaic's own script only: a project of this stack brings no tools of a program along.
FROM alpine:3.25.0@sha256:69447917796609cfd4bc55d0e4989e311549510ca3c5ee4eb768e25dce5f78bc

COPY --chmod=755 mosaic /usr/local/bin/mosaic

WORKDIR /workspace
