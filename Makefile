# Agent Dev Console: build, lint, test and generate for the Go module, web/
# and charts/adc.
#
# Each tool runs from PATH when it is installed; otherwise it runs in the
# pinned Docker image below (the only requirement is a working `docker`).
# DOCKER=1 forces the Docker images even when the tools are installed.
#
# Tool pins (change them here and in AGENTS.md together):
GO_VERSION            := 1.27.5
GO_IMAGE              := golang:1.27.5-bookworm@sha256:d4287285014a0f2664e06158c254c19ac707abbdc2120e66cf6a5b6b6d29ed8f
GOLANGCI_LINT_VERSION := v2.16.0
GOLANGCI_LINT_IMAGE   := golangci/golangci-lint:v2.16.0@sha256:8e228091f8898f4c47250baee41ec2a45efe3a4e8d34872a3d041b05ce86ff93
NODE_VERSION          := 22.22.0
NODE_IMAGE            := node:22.22.0-bookworm-slim@sha256:dd9d21971ec4395903fa6143c2b9267d048ae01ca6d3ea96f16cb30df6187d94
HELM_VERSION          := 3.16.4
HELM_IMAGE            := alpine/helm:3.16.4@sha256:9b25e60ae264940b276e32866d37e3088e70c4e2d1784b964dc3f90346281a74

SHELL := /bin/bash
.SHELLFLAGS := -eu -o pipefail -c
.DEFAULT_GOAL := all

DOCKER ?=
CACHE  := $(CURDIR)/.cache

# Harness image (images/harness, epic C8): base pinned to the kagent release in
# platform/versions.yaml (kagent.images.golangADK).
HARNESS_BASE  := $(shell sed -n 's/^ *golangADK: *//p' platform/versions.yaml)
HARNESS_IMAGE ?= adc-harness:dev

# docker run as the calling user, with the repo at /src and all caches under
# .cache/ (gitignored) so repeated runs are fast and nothing is written as root.
# DOCKER_CPUS caps each container's CPU use (several builds may share one host).
DOCKER_CPUS ?= 4
DOCKER_RUN = docker run --rm --cpus=$(DOCKER_CPUS) -u $$(id -u):$$(id -g) -v $(CURDIR):/src -w /src \
	-e GOMAXPROCS=$(DOCKER_CPUS) \
	-e HOME=/src/.cache/home -e GOCACHE=/src/.cache/go-build -e GOMODCACHE=/src/.cache/go-mod \
	-e GOLANGCI_LINT_CACHE=/src/.cache/golangci-lint -e GOTOOLCHAIN=local -e GOFLAGS=-buildvcs=false \
	-e npm_config_cache=/src/.cache/npm

tool = $(if $(and $(if $(DOCKER),,x),$(shell command -v $(1) 2>/dev/null)),$(1),$(DOCKER_RUN) --entrypoint $(1) $(2))

GO            := $(call tool,go,$(GO_IMAGE))
GOLANGCI_LINT := $(call tool,golangci-lint,$(GOLANGCI_LINT_IMAGE))
NPM           := $(call tool,npm,$(NODE_IMAGE))
HELM          := $(call tool,helm,$(HELM_IMAGE))

.PHONY: all build lint test generate go-generate api-generate go-build go-lint go-test web-deps web-build web-lint web-test chart-lint api-deps api-lint harness-image harness-check clean

all: build lint test

build: go-build web-build
lint: go-lint web-lint chart-lint api-lint
test: go-test web-test

# Code generated from api/openapi.yaml (docs/04 §4.3) is checked in:
# pkg/api/openapi.gen.go (oapi-codegen, pinned in go.mod) and
# web/src/api/schema.gen.ts (openapi-typescript, pinned in api/package.json).
generate: go-generate api-generate

go-generate: | $(CACHE)
	$(GO) generate ./...

api-generate: api-deps
	$(NPM) --prefix api run generate

$(CACHE):
	@mkdir -p $(CACHE)/home

go-build: | $(CACHE)
	$(GO) build ./...
	$(GO) build -o bin/ ./cmd/...

go-lint: | $(CACHE)
	$(GOLANGCI_LINT) run ./...

go-test: | $(CACHE)
	$(GO) test ./...

web/node_modules/.package-lock.json: web/package.json web/package-lock.json | $(CACHE)
	$(NPM) --prefix web ci --no-audit --no-fund
	@touch $@

web-deps: web/node_modules/.package-lock.json

web-build: web-deps
	$(NPM) --prefix web run build

web-lint: web-deps
	$(NPM) --prefix web run lint

web-test: web-deps
	$(NPM) --prefix web test

chart-lint: | $(CACHE)
	$(HELM) lint charts/adc

api/node_modules/.package-lock.json: api/package.json api/package-lock.json | $(CACHE)
	$(NPM) --prefix api ci --no-audit --no-fund
	@touch $@

api-deps: api/node_modules/.package-lock.json

api-lint: api-deps
	$(NPM) --prefix api run lint

# Not part of `all`: needs Docker; CI runs it only when images/harness/** or
# platform/versions.yaml changes.
harness-image:
	@test -n "$(HARNESS_BASE)" || { echo "no kagent.images.golangADK in platform/versions.yaml"; exit 1; }
	docker build --pull --build-arg BASE_IMAGE=$(HARNESS_BASE) -t $(HARNESS_IMAGE) images/harness

harness-check: harness-image
	images/harness/check.sh $(HARNESS_IMAGE)

clean:
	rm -rf bin web/dist web/node_modules api/node_modules $(CACHE)
