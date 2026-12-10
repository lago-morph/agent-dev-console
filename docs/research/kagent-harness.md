# Research: kagent's default "kagent" harness (runtime, image, thinking/effort, tools)

Source: `/tmp/kagent`, `main` at commit **`573be1043ee0db91bebc4924dc61111bdacea507`**
(2026-12-10, "feat(ui): add a Quickstart wizard and empty states (#3852)").
Paths are relative to `/tmp/kagent` unless they start with `/`. This covers only
the `kagent` harness, not the Claude, Codex, or BYO harnesses.

Other evidence:
- **Published image.** The image config and layer file listings for
  `ghcr.io/kagent-dev/kagent/golang-adk:1.1.0-alpha1` (linux/amd64 manifest
  `sha256:29430a23…`) were fetched anonymously from the ghcr.io registry API. The
  Docker daemon was not running and crane and skopeo are not installed, so the
  image was not run. Only the base and apk layers were listed with `tar t`, and
  `/lib/apk/db/installed` was read from the apk layer.
- **Python `google-adk` wheel.** `google-adk==2.16.0` (the version pinned in
  `python/uv.lock:1128-1129`) was downloaded from PyPI and its
  `anthropic_llm.py` was read. It was not executed.
- **Go SDK source.** The `anthropic-sdk-go@v1.84.0` source zip (the version
  pinned in `go/go.mod:12`) was fetched from proxy.golang.org and read.
- **GitHub search.** Issues and PRs were searched with the REST API
  (`gh api search/issues`).

---

## Q1. What implements the kagent harness, and which image runs it

**Default: the Go ADK in the `golang-adk` image.** The Python ADK can be used
only if you opt in.

- **API.** The harness type is `Harness.spec.kagent` (`go/api/v1alpha3/harness_types.go:24-34, 148-150`).
  The image comes from `spec.workload.image` if set. Otherwise it is `images.GetKagent()`
  (`go/core/internal/translator/images.go:8-15`). In both cases the image must be
  pinned by digest (`images.go:27-29`).
- **Release image catalog.** `images.kagent` is filled from the `golang-adk`
  build metadata (`scripts/harness-image-catalog.sh:6,10,22,34`; `Makefile:492-494`).
  Helm loads it through `files/builtin-harness-images.json` (`helm/kagent/templates/_helpers.tpl:4`).
  The `kagent-default` Harness is rendered by `helm/kagent/values.yaml:487-497`.
- **Build.** `make build-golang-adk` builds `go/Dockerfile` with
  `BUILD_PACKAGE=adk/cmd/main.go` (`Makefile:389-394`). The Go entry point is
  `go/adk/cmd/main.go`, and the code lives in `go/adk/pkg/...`.
- **Python ADK.** This is `python/Dockerfile` with the
  `python/packages/kagent-adk` package. It is used only if you override
  `workload.image` and set
  `workload.command: ["/.kagent/.venv/bin/kagent-adk","static"]`
  (`docs/architecture/configuration-and-compilation.md:404, 438-442`). The
  `Makefile` and `.github` workflows contain no target that builds or publishes
  a Python ADK image. Only the PyPI packages are published
  (`.github/workflows/tag.yaml:113,130,136`).

### `go/Dockerfile`: the default kagent harness image

- **Builder stage:** `cgr.dev/chainguard/go:latest` (`go/Dockerfile:2,5`). It
  compiles a static binary with `CGO_ENABLED=0` (`:28`).
- **Final stage:** `FROM alpine:${ALPINE_VERSION}`, with `ALPINE_VERSION=3.24`
  (`go/Dockerfile:3,31`; `Makefile:115-117`).
- **The only package line:** `apk upgrade --no-cache && apk add --no-cache bash ca-certificates git`
  (`go/Dockerfile:37`).
- **User and entrypoint:** `USER 65532:65532`, `HOME=/home/kagent`, `ENTRYPOINT ["/app"]` (`:45-46,53`).
- **Published image history** (1.1.0-alpha1, amd64) confirms the same steps: the
  base is `alpine-minirootfs-3.24.4`, followed by exactly that `apk add bash ca-certificates git` RUN.
  `go/Dockerfile` has not changed in the shallow history (the last touch is the
  graft commit 88755e48, 2026-12-02).
- **Installed apk packages** (from `/lib/apk/db/installed` in that image):
  `alpine-baselayout(-data) alpine-keys alpine-release apk-tools bash brotli-libs busybox busybox-binsh c-ares ca-certificates ca-certificates-bundle git git-init-template libapk libcrypto3 libcurl libexpat libidn2 libncursesw libpsl libssl3 libunistring musl musl-utils ncurses-terminfo-base nghttp2-libs pcre2 readline scanelf ssl_client zlib zstd-libs`.

### `python/Dockerfile`: the Python ADK image (opt-in only)

- **Base:** `debian:bookworm-slim` (`python/Dockerfile:5`). `uv` is copied from
  `ghcr.io/astral-sh/uv:0.12.3` (`:1-2,7`).
- **apt:** `apt-get install -y --no-install-recommends bash ca-certificates libstdc++6` (`:8-11`).
- **Python:** a standalone CPython (default `TOOLS_PYTHON_VERSION=3.13`, `:14`)
  plus the kagent-adk venv (`:28-32,38-46`). pip is removed (`:31-32`).

---

## Q2. Can the kagent harness send adaptive thinking and `output_config.effort` to Anthropic?

**Answer: NO for the direct `anthropic` provider (Go or Python). PARTIAL and
unverified through the Bedrock provider.**

### Go ADK, the default path

- **ModelConfig fields.** `AnthropicConfig` has only `baseUrl`, `maxTokens`,
  `temperature`, `topP`, `topK`, `promptCaching` and `cacheTTL`
  (`go/api/v1alpha3/modelconfig_types.go:129-193`). It has no thinking or effort
  field and no raw or extra request-params field. The only header map is
  `spec.defaultHeaders` (`:617`), which carries headers, not request-body fields.
- **Proto.** `ADKAnthropic` carries the same set of fields
  (`proto/kagent/config/v1/adk.proto:139-162`).
- **Translator.** `go/core/internal/translator/adkconfig/model.go:169-181` copies
  only those fields.
- **Runtime wiring.** `go/adk/pkg/agent/agent.go:341-357` builds
  `models.AnthropicConfig` (`go/adk/pkg/models/anthropic.go:28-45`) from those
  fields alone.
- **Request builder.** `buildAnthropicParams` (`go/adk/pkg/models/anthropic_adk.go:64-105`)
  and `applyAnthropicConfig` (`:107-117`) set model, messages, max_tokens
  (default 8192, `:19`), system, temperature, top_p, top_k,
  `OutputConfig.Format` (structured output only, `:95-97`), tools, and cache
  breakpoints. They never set `params.Thinking` or `params.OutputConfig.Effort`,
  and they ignore `req.Config.ThinkingConfig`.
- **SDK already has the types.** `anthropic-sdk-go v1.84.0` (`go/go.mod:12`)
  defines `ThinkingConfigAdaptiveParam` (`message.go:12954`),
  `MessageNewParams.Thinking` (`message.go:17915`) and `OutputConfigParam.Effort`
  with values up to `xhigh`/`max` (`message.go:10672-10705`). No dependency
  bump is needed.
- **Env vars.** The only Anthropic-related runtime variable is
  `ANTHROPIC_API_KEY` (`go/core/pkg/env/providers.go:31-34`).
  `EXPERIMENTAL_ANTHROPIC_SELF_HOSTED_SANDBOXES_*` (`go/core/pkg/env/controller.go:9-15`)
  configures the controller's sandbox launcher and has nothing to do with model
  requests.
- **Harness, AgentTemplate and ModelProviderConfig.** None of them has a
  thinking or effort field. `KagentHarness` has only `memory` and `compaction`
  (`harness_types.go:24-34`). `Harness.spec.env` is free-form, but no code reads
  a thinking or effort variable.

### OpenAI `reasoningEffort` path

- `OpenAIConfig.reasoningEffort` exists, with values
  none/minimal/low/medium/high/xhigh (`modelconfig_types.go:267-269, 292-296`;
  `adk.proto:83`).
- It is sent as `reasoning_effort` on Chat Completions
  (`go/adk/pkg/models/openai_adk.go:236-237`; Python `_openai.py:698-699`) or as
  `reasoning.effort` on the Responses API (`_openai.py:853-854`).
- With `openAI.baseUrl` pointed at Anthropic's OpenAI-compatible endpoint (or a
  gateway such as LiteLLM), `reasoning_effort` would reach that endpoint.
  Whether the endpoint turns it into adaptive thinking or `output_config.effort`
  is **NOT DETERMINED**: it is outside the repo.

### Bedrock path

- `BedrockConfig.additionalModelRequestFields` is forwarded as-is
  (`modelconfig_types.go:368-376`; `adkconfig/model.go:467-475`;
  `go/adk/pkg/models/bedrock.go:334-342`).
- If a `thinking` key is present, temperature and top_p are dropped
  (`bedrock.go:273-275`).
- Bedrock reasoning blocks are kept and replayed with their signatures
  (`bedrock.go:377-495, 663-712`; merged PRs #1732 and #1873).
- Sending `{"thinking":{"type":"adaptive"},"output_config":{"effort":"high"}}`
  this way is therefore plumbed. Whether Bedrock Converse accepts those keys is
  **NOT DETERMINED** from the repo.

### Python ADK (opt-in only)

- `KAgentAnthropicLlm` is a subclass of upstream `google.adk.models.anthropic_llm.AnthropicLlm`
  (`python/packages/kagent-adk/src/kagent/adk/models/_anthropic.py:108-165`).
  It is built with only model, base_url, headers, prompt caching and timeout
  (`kagent/adk/types.py:623-632`).
- Upstream google-adk 2.16.0 does support both features:
  - `ThinkingConfig(thinking_budget=-1)` becomes `thinking: {type: adaptive}`
    (`anthropic_llm.py:207-267`).
  - `AnthropicGenerateContentConfig.effort` becomes `output_config.effort`
    (`anthropic_llm.py:331-400, 1533, 1628`).
- However, kagent never sets `generate_content_config` on the Agent
  (`types.py:496-504`; a grep for `generate_content_config` or `thinking_config`
  in kagent-adk finds nothing). The Python path is therefore also **not
  configurable**.
- LiteLLM is not used by kagent-adk. A grep finds no `extra_body` or
  `additional_params` either.

### Issues, PRs and design docs

- There is no open or closed issue or PR about Anthropic-direct thinking or
  effort.
- Related open items:
  - #3082 "Preserve provider-returned reasoning in agent traces"
  - #3297 "Show model reasoning separately in the web UI"
  - #2986 "Carry reasoning … in the public A2A metadata contract"
  - #3242 (open PR) "parse typed content chunks from reasoning models"
- Merged precedents: #1732 (Bedrock extended thinking) and #2418, #2345, #2227
  (OpenAI reasoningEffort values).
- No design doc under `design/` or `docs/` mentions Anthropic thinking. The
  closest is `docs/architecture/usage-extension.md:69` (`reasoningTokens`).

### Smallest change to enable it: one kagent PR

1. **API.** Add `thinking` (enum: `disabled|adaptive`) and `effort` (enum:
   `low|medium|high|xhigh|max`) to `v1alpha3.AnthropicConfig`
   (`modelconfig_types.go:129`), then regenerate the CRDs.
2. **Proto and runtime config.** Add the same two fields to `ADKAnthropic`
   (`adk.proto:139`). Map them in `adkconfig/model.go:169-181` and
   `agent.go:346-356`, and add them to `models.AnthropicConfig`.
3. **Request builder.** In `applyAnthropicConfig` (`anthropic_adk.go:107-117`),
   set `params.Thinking = ThinkingConfigParamUnion{OfAdaptive: …}` and
   `params.OutputConfig.Effort`. When thinking is on, skip temperature, top_p
   and top_k (Bedrock does the same at `bedrock.go:273-275`).
4. **Required in the same PR: preserve thinking blocks.** The Anthropic client
   discards them (see Q5). When thinking is on and an assistant turn ends in
   `tool_use`, the next request has to send that turn's thinking blocks back,
   with their signatures. Otherwise the API is expected to reject tool-use
   turns. This expectation comes from Anthropic API behavior, not from this
   repo. The Bedrock client (`bedrock.go:377-495, 663-712`) shows the pattern
   to copy into `anthropic_adk.go`. Without this step, items 1-3 are not
   usable.

**A proxy workaround is not viable.** One could point `anthropic.baseUrl` at a
proxy that injects `thinking` and `effort`, since `baseUrl` is configurable
(`modelconfig_types.go:132`). That still hits the same thinking-block loss.

---

## Q3. Tools for making HTTP API calls in the kagent harness

### Built-in tools (Go ADK)

- The full set is `read_file`, `write_file`, `edit_file`, `list_files`,
  `grep_file`, `bash` (`go/adk/pkg/tools/builtin.go:145,167,188,213,240,284`)
  plus `ask_user` (`go/adk/pkg/tools/ask_user.go:41`). Python registers the same
  set (`docs/architecture/process-configuration.md:261-263`).
- **There is no built-in HTTP or fetch tool.** A grep for
  `http_request|web_fetch|fetch_url|"fetch"|webfetch` in `go/adk` and kagent-adk
  finds only a test file.
- Bash is on by default. It can be turned off with
  `runtime.builtin_tools.disable_bash`, or in Helm with
  `config.runtimeDefaults.builtinTools.disableBash`
  (`process-configuration.md:264-269`; `builtin.go:272-274`).
- HTTP access is otherwise possible only through MCP tools (`AgentTemplate.tools[].mcp`).

### Where the shell runs

The bash tool runs in the same container and process tree as the harness.
`executeCommand` calls `exec.CommandContext(ctx, "bash", "-c", command)` with
`cmd.Dir = /data/workspace` and `cmd.Env = os.Environ() (+PYTHONPATH, +venv PATH)`
(`go/adk/pkg/tools/command.go:97-108, 57-82`; `builtin.go:67-74, 299-305`).
It therefore sees exactly the binaries in the `golang-adk` image, inside the
Substrate actor sandbox ("The sandbox owns isolation", `command.go:57-58`).

### Binaries in the image

Checked against the published 1.1.0-alpha1 layers. The package list follows from
`go/Dockerfile:31,37`.

| Binary | Present? | Notes |
|---|---|---|
| `wget` | **yes, BusyBox** | `usr/bin/wget -> /bin/busybox`. HTTPS works through `ssl_client` (package `ssl_client`, `/usr/bin/ssl_client`). Supports `--header`, `--post-data` and `-O-` (BusyBox wget). |
| `curl` | no | Only `libcurl` is installed, as a git dependency. `git-remote-https` uses it. |
| `bash`, `sh`, `ash` | yes | bash 5 from apk. `sh` and `ash` are BusyBox. |
| `nc` | yes, BusyBox | `usr/bin/nc -> /bin/busybox` |
| `git` | yes | Includes `git-remote-http(s)`. |
| `python3`, `node`, `go`, `perl`, `jq`, `openssl` | **no** | No file under `bin`, `usr/bin` or `usr/local/bin`. `libssl3` and `libcrypto3` are libraries only. |
| Other BusyBox applets | yes | `awk`, `sed`, `base64`, `sha256sum`, `xxd`, `hexdump`, `nslookup`, `timeout`, `bc`, `dc`, `tar`, `unzip`, `vi` |

### Languages available at runtime

Only bash, BusyBox ash and BusyBox awk/sed. An agent can script API calls with
`wget -qO- --header 'Authorization: …' --post-data '…' URL` and parse the
output with awk or sed, since there is no jq.

The image cannot run Python, Node, Go or Perl programs. The `/app` Go binary is
the harness and is not a general-purpose tool.

`apk add` at runtime fails because the process runs as UID 65532
(`go/Dockerfile:45`) and apk needs root. This is inferred from that line, not
tested. The Python ADK image (opt-in only) would add `python3` (the standalone
CPython in `/python`, venv on PATH, `python/Dockerfile:38-46`) but no `wget` or
`curl`. The Debian slim package contents are **NOT DETERMINED**.

---

## Q4. Is there a supported step to install packages before the snapshot?

**No package-install or setup-script hook exists.** The supported route is a
custom image.

- **Custom image.** Set `Harness.spec.workload.image`, a digest-pinned OCI
  image. It is "supported by all harnesses" (`harness_types.go:110-117`) and is
  chosen over the built-in image (`images.go:10-11`). For example, build
  `FROM ghcr.io/kagent-dev/kagent/golang-adk@sha256:…` with
  `USER root; RUN apk add curl jq python3; USER 65532`. The kagent harness also
  accepts `workload.command` and `workload.args` (`harness_types.go:119-131`).
  A mismatched controller/ADK version is unsupported
  (`process-configuration.md:245-249`), so rebuild per release.
- **Golden preparation.** It exists, but it only checks out Git. Golden
  preparation checks out `workspace.repositories[0]` into `/data/workspace`, and
  Substrate snapshots the VOLUMES (`docs/architecture/workspace-sources.md:3-7, 40-41, 70-73, 96-98`).
  The same doc says it plainly: "Submodules, LFS downloads, dependency
  installation, setup scripts, SSH, and multiple repositories are not
  implemented" (`workspace-sources.md:131-132`).
- **SandboxTemplate.** Its fields are workspace, workload.image, env, substrate
  and egressPolicyRefs (`go/api/v1alpha3/sandboxtemplate_types.go:24-55`). It
  has "no startup command" (`docs/architecture/sandboxes.md:39-40`), and "The
  tools image supplies installed programs" (`sandboxes.md:217-218`). It covers
  standalone sandboxes, not the agent harness.
- **Harness and AgentTemplate.** `Harness.spec.env` takes literal environment
  variables only. `runtime.builtin_tools.bash_venv_path` can prepend an existing
  venv's `bin` directory to PATH for bash (`process-configuration.md:270-271`;
  `command.go:78-80`), but it does not install anything.
- **Skills and plugins** (`AgentTemplateSpec.skills/plugins`) deliver files to
  `/skills` and `/plugins`, not system packages. Whether a skill could ship a
  static binary that runs is **NOT DETERMINED** (not tested).
- **For comparison:** the Claude and Codex harness images add `libgcc`,
  `libstdc++` (and `ripgrep` for Claude) (`go/harness/claude/Dockerfile:28`,
  `go/harness/codex/Dockerfile:27`). The kagent harness image does not.

---

## Q5. Does the thinking-block dropping still exist at `573be104`?

**Yes, in the Anthropic (Go) client.** The line numbers are nearly unchanged from
the prior finding.

- **Streaming** (`go/adk/pkg/models/anthropic_adk.go:350-394`):
  - `ContentBlockStartEvent` keeps only `tool_use` (`:356-366`).
  - `ContentBlockDeltaEvent` handles only `text_delta` and `input_json_delta`
    (`:367-389`).
  - `thinking_delta` and `signature_delta` are silently ignored.
- **Non-streaming** (`:445-464`): the content switch handles only `text` and
  `tool_use`. `thinking` and `redacted_thinking` blocks are dropped.
- **Request side** (`:215-229`): there is no handling of `Thought` parts or
  thought signatures, so thinking blocks could never be replayed. A comment at
  `:140-142` mentions thinking blocks only with respect to cache breakpoints.
- **Bedrock** (`bedrock.go:377-495, 663-712`) preserves thinking.
- **Python ADK** (upstream google-adk 2.16) handles thinking blocks itself
  (`anthropic_llm.py:132-133, 200-203`), but kagent never turns thinking on.
- Last relevant commits to `anthropic_adk.go`: aaa5f0d6 (2026-12-07, tool input
  schema) and ab6a5e49 (2026-12-03, adk-go bump). Neither touched thinking.
