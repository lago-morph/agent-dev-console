# SP-27 results: default-template Skills / plugins / MCP tools that need egress (GAP-28)

Bead adc-6qj.20 · date 2026-12-12 · cluster `agent-dev-console-dev` · re-run: `./run.sh`
(`SKIP_GIT=1` skips phase 1; cleanup: `./run.sh cleanup`)

## Versions

| Component | Image |
|---|---|
| kagent controller | `ghcr.io/kagent-dev/kagent/controller:1.1.0-beta1` (source read at tag `v1.1.0-beta1`, `17c07e52`) |
| Agent runtime (Harness `adc-kagent`, Go ADK) | `ghcr.io/kagent-dev/kagent/golang-adk@sha256:58a4d150…` (MCP client UA `google-adk/2.9.0 gl-go/1.27.5`) |
| Substrate | `ateapi`/`atecontroller`/`ate-idp-server`/`kubernetes-secrets` `v1.1.0-rc.1`; egress `atenet-egress` = `cr.agentgateway.dev/agentgateway:v1.7.0` |
| agentgateway (own Gateway `sp27-egress`) | controller `v1.8.1` |

## Setup (manifests in this directory)

* `servers.yaml` — namespace `spike-sp27`: `sp27-git` (smart-HTTP git server: alpine/git + busybox
  httpd CGI running `git upload-pack --stateless-rpc`; one deterministic commit with a standalone
  skill `sp27-skill/SKILL.md` and an Agent Plugins package `plugin/` with `plugin.json`,
  `skills/sp27-plugin-skill/SKILL.md` and `mcp.json` → `sp27-mcp2`); `sp27-llm` (own stub-llm; the
  scripted tool is picked per case through `/tmp/sp27-tool` in the pod, so the same Agent can call
  `bash` or the MCP tool); `sp27-mcp2` (own stub-mcp, only named by the plugin's `mcp.json`).
* `gateway.yaml` — own egress Gateway `sp27-egress` (ClusterIP :8080) with one 06-shaped Connection
  route `/c/sp27-conn/echo` → echo-origin (api-key check on `X-ADC-Gateway-Token`, strip, backend
  credential), as in SP-02.
* `kagent.yaml` — `adc-runtime`: `EgressPolicy sp27-egress` (06 §4, origin = own Gateway),
  `ModelConfig sp27-stub`, `RemoteMCPServer sp27-mcp` → `http://stub-mcp.adc-stubs.svc.cluster.local:8080/mcp`,
  and two "default templates": `sp27-default-git` (MCP tool + git skill + git plugin) and
  `sp27-default` (MCP tool + OCI skill `helm-release-management` from
  `ghcr.io/kagent-dev/kagent/tools@sha256:93d24e26…`, the image of kagent's own Helm skill catalog).
* `agents.yaml` — `sp27-a` (**with** `egressPolicyRefs: [sp27-egress]`, i.e. a Worker with
  Connections) and `sp27-b` (no `egressPolicyRefs`). run.sh generates their AgentTemplates
  `sp27-a`/`sp27-b` from the default template by the 06 §3.6.1 merge (tools/skills/plugins copied
  verbatim; modelConfig/description/systemPrompt set by "the console"); Agents use `template.ref`.

## Questions → observed facts

| # | Question | Observed |
|---|---|---|
| G1 | Git skill/plugin source in the default template, Worker **with** Connections (`sp27-a`) and **without** (`sp27-b`) | **Both fail the same way.** The golden runtime runs `git fetch` at start-up and gets `Could not resolve host: sp27-git…` → `materialize Agent Plugins: … materialize skill "sp27-skill": exit status 128` → runtime exits → `Ready=False ActorTemplateRetrying` (`GoldenActorCrashed`, wakeup probe refused) and retries forever. **No request ever reached sp27-git** (G2). |
| G3 | Same, after adding the git origin explicitly to the Agent's EgressPolicy (the "explicit egress" route) | **No change**: next golden retry fails identically, still 0 requests (G4). EgressPolicy grants never enter the golden. |
| T1/T2 | Default-template MCP tool (RemoteMCPServer, HTTP) with/without Connections | **Works for both.** `adc_probe_tool` is offered to the model; `tools/call` reaches stub-mcp (from `atenet-egress`, 10.244.173.114) and the answer comes back. kagent adds the MCP URL's origin itself; it is **merged** with the `egressPolicyRefs` grant (gateway origin), not replaced by it. |
| K1 | OCI skill (digest-pinned image) with/without Connections | **Works for both.** `/skills/helm-release-management/SKILL.md` present; the agent itself cannot reach `ghcr.io` (`bad address`, D2): Substrate pulls/mounts the image, no agent egress involved. |
| C1 | Connection path still works next to the template's egress (`sp27-a`) | 200, echo-origin gets `Authorization: Bearer <CRED>`; `sp27-b` (no Connections): `bad address` for the Gateway. |
| D1 | Can agent code (bash) use the MCP tool's origin directly? | **Yes, both agents**: `wget http://stub-mcp…:8080/mcp` → reaches stub-mcp (405). The MCP origin is an ordinary allowlist entry for the whole Actor, not only for the ADK MCP client. |
| (code) | Plugin `mcp.json` MCP servers | Not testable live (no git plugin materializes; no OCI plugin image available). Code: plugin MCP servers are added to the ADK config **at runtime** (`go/adk/pkg/config/agentplugins.go:41,57`), after compilation; the compiled egress list only contains template MCP URLs (`adkconfig/builder.go:138,299`) → their origins are **not** in the allowlist. |

Code basis (kagent `v1.1.0-beta1`):
* Compile time: skill/plugin **git URL / S3 endpoint origins are added** to the revision's egress
  destinations (`translator/skills.go:94-106`, `adkconfig/builder.go:138`), MCP tool URLs too
  (`builder.go:299-308`); the controller **merges** them with the `egressPolicyRefs` grant
  (`controller/reconciler.go:122`, `egress.MergeAccess`). So *at runtime* both reach their origins
  with or without Connections.
* But git/S3 skills are **fetched by the golden runtime at start-up**, and the golden egress
  policy is only control plane + `Agent.spec.workspace` repository (`substrate/policy.go:164-185`
  "Runtime grants … do not enter a golden"; `translator/compiler.go:169,190` GoldenAccess = workspace
  only). kagent's docs admit it: "Existing Git and S3 fetches remain runtime operations and retain
  their golden-runtime networking limitations" (`docs/architecture/configuration-and-compilation.md:437-438`).
* OCI sources: "Substrate pulls and mounts the whole image … kagent neither copies those
  credentials into agent configuration nor adds registry destinations to agent egress" (same doc
  :405-411). Private registries need Substrate worker registry credentials.

Evidence: trimmed output of `./run.sh` (2026-12-12 04:54–05:05 UTC):

```
=== phase 1: default template with git skill + git plugin (commit 461a9130ef2c…) ===
--- sp27-a: Ready=ActorTemplatePending; runtime log:
    04:55:21 fatal: unable to access 'http://sp27-git.spike-sp27.svc.cluster.local:8080/cgi-bin/git/skills.git/': Could not resolve host: sp27-git.spike-sp27.svc.cluster.local (Domain name not found)
    04:55:21 materialize Agent Plugins: materialize agent plugins: materialize skill "sp27-skill": exit status 128
PASS G1-sp27-a: git skill source NOT reachable during golden preparation (with Connections) -> materialize fails, Agent not Ready
PASS G1-sp27-b: git skill source NOT reachable during golden preparation (without Connections) -> materialize fails, Agent not Ready
PASS G2: sp27-git received 0 request(s) from any agent
--- sp27-a after adding http://sp27-git.spike-sp27.svc.cluster.local:8080 to EgressPolicy sp27-egress (next golden retry):
    04:56:20 fatal: unable to access '…': Could not resolve host: sp27-git.spike-sp27.svc.cluster.local (Domain name not found)
PASS G3: explicit EgressPolicy destination for the git origin does not help: golden egress ignores EgressPolicy grants
PASS G4: still no request at sp27-git
=== phase 2: default template with RemoteMCPServer (stub-mcp) + OCI skill ===
Agent sp27-a: Accepted=True EgressPoliciesApplied=True ResolvedRefs=True Compatible=True Ready=True
Agent sp27-b: Accepted=True EgressPoliciesApplied=True ResolvedRefs=True Compatible=True Ready=True
    T1 tools offered: read_file,write_file,edit_file,list_files,grep_file,bash,ask_user,adc_probe_tool,list_skills,load_skill,load_skill_resource
PASS T1-sp27-a / T1-sp27-b: default-template MCP tool adc_probe_tool offered to the model
    T2 stub-mcp record: {"seq":83,"source":"10.244.173.114:34032","mcp_method":"tools/call","tool":"adc_probe_tool","arguments":{"text":"sh -c sp27-T2-sp27-a-52ace4; …"}}
PASS T2-sp27-a / T2-sp27-b: MCP tools/call reaches stub-mcp (source 10.244.173.114; atenet-egress = 10.244.173.114)
    K1 agent saw: helm-release-management --- name: helm-release-management description: Inspect, upgrade, …
PASS K1-sp27-a / K1-sp27-b: OCI skill materialized in /skills (no agent egress needed)
    D1 agent saw: Connecting to stub-mcp.adc-stubs.svc.cluster.local:8080 (10.111.183.191:8080) HTTP/1.1 405 Method Not Allowed
OBSERVED D1-sp27-a / D1-sp27-b: agent's own code (bash wget) reaches the MCP origin directly: yes
OBSERVED D2-sp27-a / D2-sp27-b: OCI registry origin (ghcr.io) from agent code: bad address
    C1 echo-origin record: {"seq":458,"target":"/sp27-conn/sp27-C1-sp27-a-52ace4","auth":"Bearer <CRED>"}
PASS C1-sp27-a: Connection via egress Gateway still works alongside the template's MCP/skill egress
    C1 agent saw: wget: bad address 'sp27-egress.spike-sp27.svc.cluster.local:8080'
PASS C1-sp27-b: no Connections -> egress Gateway not reachable
OBSERVED X1: sp27-a (phase 2 template has no git source) -> git origin: bad address
```

Other observations:
* stub-mcp's JSON-only (no SSE) streamable-HTTP answers are enough for the Go ADK MCP client
  (`initialize`, `notifications/initialized`, `tools/list`, `tools/call`; it also sends
  `server/discover`, answered with "Method not found" without harm).
* Go ADK exposes skills to the model as tools `list_skills`, `load_skill`, `load_skill_resource`.
* The MCP tool call path egresses via Substrate's `atenet-egress`, not via the project's egress
  Gateway, so it bypasses the Connection/gateway model entirely (no per-Connection authorization,
  no gateway logging), and the origin is open to any code in the Actor (D1).
* A Worker with git skills never becomes Ready and kagent keeps retrying the golden build
  (`ActorTemplateRetrying`); the failure is visible only in the runtime log on the WorkerPool pod.

## Conclusion

* **MCP tools from the default template work for Workers with and without Connections**: kagent
  adds the RemoteMCPServer URL origin to the Actor's allowlist itself and merges it with the
  `egressPolicyRefs` grant. No Connection or Helm-provided egress is needed — and the origin is
  then reachable by any agent code, not only through the MCP client.
* **OCI skills work for both** (Substrate pulls the image; no agent egress).
* **Git and S3 skill/plugin sources do not work at all in kagent v1.1.0-beta1 (Go ADK), with or
  without Connections**: they are fetched during golden preparation, whose egress contains only the
  control plane and the workspace repository. Neither the automatic runtime allowlist entry nor an
  explicit EgressPolicy destination helps. (S3 is the same code path; not run live.)
* **Plugin `mcp.json` MCP servers are not added to the allowlist** (code). With an OCI plugin they
  would be reachable only if the origin is granted at runtime, e.g. by an EgressPolicy destination.
* The 07 wording "reach their targets **only** through Connections or explicit Helm-provided egress"
  is **not** what kagent does: template MCP origins are reachable without either.

## Can now be written

* **06 §3.6.1 "Egress for tools/skills" / GAP-28**: replace "not verified — GAP-28" with: MCP tools
  (RemoteMCPServer, HTTP/SSE) in the default template are reachable for every Worker, with or
  without Connections; kagent adds their origin to the Actor allowlist and merges it with the
  per-agent EgressPolicy (SP-27). Skills/plugins in the default template **must be OCI**
  (digest-pinned images, pulled by Substrate with the WorkerPool's registry credentials); git and
  S3 sources are not supported by kagent v1.1.0-beta1 (golden preparation cannot reach them; the
  Agent never becomes Ready). Plugin `mcp.json` servers are not allowlisted (use RemoteMCPServer in
  the template instead). Adapter-side merge (§3.6.1) can stay as designed; the merge itself works.
* **04 / Helm schema (`runtime.kagent.defaultTemplate.spec`)**: document "skills/plugins: OCI only";
  optionally reject git/bucket sources at chart render time (owner decision, see below).
* **06 GAP-28 row**: resolved by SP-27 as above; residual: security note that platform MCP origins
  are open to all agent code (not gateway-mediated).
* **07 IT-RAG-34 (T3 part)**: expected result: with a default template containing a RemoteMCPServer
  tool (stub-mcp) and an OCI skill, a Worker with Connections and one without both list and call the
  MCP tool (stub-mcp records `tools/call` from Substrate egress) and have the skill in `/skills`;
  the Worker with Connections still reaches its Connection through the egress Gateway. Drop the
  "only through Connections or explicit Helm-provided egress" clause (not true for MCP origins).
  If the test keeps a git-skill variant, its expected result is "Agent not Ready
  (`ActorTemplateRetrying`), runtime log `Could not resolve host`".

## Still open

* **Owner decision**: platform MCP origins bypass the egress Gateway and are reachable by any agent
  code (D1). Accept (platform-chosen, Helm-controlled origins) or require platform MCP servers to be
  reached through the egress Gateway (e.g. RemoteMCPServer URL = a gateway route + header token)?
  The latter is not tested here.
* Whether to reject git/S3 skill sources in the Helm chart or just document "OCI only".
* OCI **plugins** (Agent Plugins package with `mcp.json`) not tested live (no image); private OCI
  registries need Substrate worker credentials (not tested).
* MCP servers needing credentials (`RemoteMCPServer.headersFrom` Secret) combined with
  `egressPolicyRefs`: not tested (possible `EgressGrantConflict` only if the same origin+header is
  also in the EgressPolicy, which 06 never does).
* Whether a later kagent release adds skill-source origins to golden egress (kagent docs call it a
  "limitation"; worth re-checking on upgrade).
