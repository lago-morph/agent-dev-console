# adc-harness: the kagent Go ADK harness image plus curl and jq (git is in the base).
#
# Base: the `kagent` entry of `harnessImages` in the kagent controller config of
# kagent v1.1.0-beta1 (ConfigMap kagent/kagent-controller; also Agent
# status.workloadImage of agents on the default Harness). It is a multi-arch OCI
# index; Docker picks the platform's manifest (linux/amd64 on the dev cluster).
# Rebuild per kagent release: a mismatched controller/ADK version is unsupported
# (docs/research/kagent-harness.md, Q4; 00 §15.5).
ARG BASE_IMAGE=ghcr.io/kagent-dev/kagent/golang-adk@sha256:58a4d1509aefd62dc60e2724d24240d952d481a30cfc67006ddf799a93c3ca36
FROM ${BASE_IMAGE}

# The base runs as 65532:65532 (user kagent, HOME=/home/kagent); apk needs root.
USER 0:0
RUN apk add --no-cache curl git jq \
 && curl --version >/dev/null && git --version >/dev/null && jq --version >/dev/null

# Back to the UID/GID the installed kagent expects. HOME, WORKDIR and the
# ENTRYPOINT ["/app"] are inherited from the base.
USER 65532:65532

LABEL org.opencontainers.image.title="adc-harness" \
      org.opencontainers.image.description="kagent Go ADK harness (v1.1.0-beta1) with curl, git and jq" \
      org.opencontainers.image.base.name="ghcr.io/kagent-dev/kagent/golang-adk@sha256:58a4d1509aefd62dc60e2724d24240d952d481a30cfc67006ddf799a93c3ca36"
