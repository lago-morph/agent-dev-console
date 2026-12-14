# Image of the console (docs/04 §3.2): the adc-console binary, the built UI
# and git >= 2.38 (the GitOps writer runs git merge-tree --write-tree,
# docs/owner-review/2026-12-14-orch/adc-8b9.md item 1) with CA certificates
# for HTTPS. Build from the repository root, sending only what the build
# needs as context:
#   tar -c --exclude web/node_modules --exclude web/dist go.mod go.sum pkg cmd/adc-console web |
#     docker build -f cmd/adc-console/Dockerfile -t adc-console:dev -
# Build images = the Makefile's NODE_IMAGE and GO_IMAGE pins; runtime =
# Debian bookworm slim (git 2.39), non-root.
FROM node:22.22.0-bookworm-slim@sha256:dd9d21971ec4395903fa6143c2b9267d048ae01ca6d3ea96f16cb30df6187d94 AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

FROM golang:1.27.5-bookworm@sha256:d4287285014a0f2664e06158c254c19ac707abbdc2120e66cf6a5b6b6d29ed8f AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY pkg/ pkg/
COPY cmd/adc-console/ cmd/adc-console/
RUN CGO_ENABLED=0 GOFLAGS=-buildvcs=false go build -trimpath -ldflags=-s -o /out/adc-console ./cmd/adc-console

FROM debian:bookworm-slim@sha256:e67eeead736ff7bbe258ef088bff683635c561b1fcfefad0806c1df4ab49ce0e
RUN apt-get update \
 && apt-get install -y --no-install-recommends git ca-certificates \
 && rm -rf /var/lib/apt/lists/* \
 && git --version
COPY --from=build /out/adc-console /usr/local/bin/adc-console
COPY --from=web /src/web/dist /usr/share/adc-console/ui
USER 65532:65532
ENV HOME=/tmp
EXPOSE 8080 8081
ENTRYPOINT ["/usr/local/bin/adc-console", "--ui-dir=/usr/share/adc-console/ui"]
