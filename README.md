# Agent Dev Console

**A usability layer over [kagent](https://kagent.dev) that makes developing triggered AI agents
on Kubernetes simpler: a web console where a small dev team sets up what each agent may call,
with which credentials, on which model, and how the outside world can reach it. Without writing
YAML and without putting a secret in git.**

> **Status: release 0.1, in active early development.** 0.1 is the MVP the owner accepted on
> 2026-12-16, plus per-origin Connection credentials. It runs on one test platform (a kind
> cluster behind a Cloudflare tunnel). No container images are published (the Dockerfiles to build
> them are provided), and APIs and stored formats may still change. See the [roadmap](docs/roadmap.md) for what comes next.

## Why it exists

Agent runtimes like [kagent](https://kagent.dev) can run agents on Kubernetes, but setting one up
for a team means hand-writing agents, model configs, egress policies, gateway routes and secrets.
Then you have to keep them consistent and decide who may change what. The console sits on top of
that and gives the team:

* **A small object model instead of runtime YAML.** You define Workers (agents), Prompts,
  Models, Connections (the outside APIs an agent may call), GitRepositories, Endpoints (how
  callers reach a Worker) and Credentials. The console generates the runtime objects from them.
* **Least-privilege egress.** An agent reaches only the origins of the Connections attached to
  it, optionally narrowed to path prefixes and methods, over HTTPS. Each origin has its own
  credential, which the gateway injects on the way out. The agent never sees it.
* **Secrets stay out of git.** Credential values go to your secret store through the External
  Secrets Operator. Git and the generated manifests hold only references.
* **GitOps by construction.** Every change is a commit to a GitOps repository that names the
  person who made it. ArgoCD applies it, and git history is your audit trail.
* **Two roles with simple guard rails.** Admins and users, plus per-object "Admin edit" and
  "Admin connect" flags and a per-relationship "Admin relate" flag. Admins decide which Models,
  Connections and Credentials users may use, and users build their own Workers from them.
* **Authenticated entry points.** Endpoints of type `open`, `bearer-token` or `webhook`
  (Standard Webhooks and GitHub signatures) give each Worker internal and external URLs. An
  Inbound Auth Proxy authenticates every call before it reaches the agent.

The console is a *setup* tool. It does not run agents or chat with them; kagent does that.
kagent (and agentgateway, ArgoCD, the External Secrets Operator) are supplied by the platform the
console is installed on; the console does not bundle or control them. One goal is to make
kagent's own UI unnecessary for developers.

## What 0.1 includes

* Console UI and REST API for all seven object kinds. OIDC sign-in (Cloudflare tested; Google
  described). Dark mode. A usable layout at phone width.
* Runtime adapter for **kagent** (with agentgateway for egress and inbound routing). One Runtime
  Agent per Worker and Model. Anthropic models, with model fields defined in the Helm values.
* Connections with several origins, optional path/method rules and a credential per origin.
* Endpoints with internal and external sides, served by the Inbound Auth Proxy.
* A read-only **session viewer** per Worker. Anyone who can view the Worker sees the session
  list. People who can edit the Worker can open a transcript or download it as JSONL.
* An admin **"Act as user"** switch, so admins can see the console as a user sees it.
* Credentials created by admins start as "Admin connect" (only admins attach them).
* A Helm chart (`charts/adc`) that also renders the agentgateway Gateways, the ArgoCD
  Application and the External Secrets wiring. Tracing and logs go to an OpenTelemetry Collector.

Not in 0.1: other runtimes, model providers other than Anthropic, published images (none are
planned: build them from the provided Dockerfiles), and
production hardening beyond the MVP's tests. The [roadmap](docs/roadmap.md) lists the ideas for
0.2 and 0.3.

## Adopting it

You need a Kubernetes cluster with kagent, agentgateway, ArgoCD, the External Secrets Operator
and a secret store, an OIDC provider, a GitOps repository and a model API key. The
**[installation guide](docs/install/README.md)** walks through the platform, the Helm values,
the login, the install and the first objects. The owner's own test platform is scripted in
[`platform/`](platform/README.md) as a worked example. To wire the console into another environment
(for example AWS), the [integration guide](docs/install/integration/README.md) maps the interface
points.

```sh
helm install adc charts/adc -n adc-system --create-namespace -f my-values.yaml
```

## Repository map

| Path | What |
| --- | --- |
| [`docs/`](docs/README.md) | Documentation: install guide, roadmap, design documents, test infrastructure |
| `cmd/`, `pkg/` | The console API server and the Inbound Auth Proxy (Go) |
| `web/` | The console UI (React, TypeScript, Vite) |
| `api/openapi.yaml` | The REST API contract |
| `charts/` | Helm charts: `adc` (console) and `adc-inbound-proxy` |
| `images/harness/` | The agent harness image |
| `platform/` | Scripts that build the test platform on kind |
| `test/` | Stubs, cluster smoke tests and acceptance checks |
| [`util/`](util/README.md) | Owner utilities outside the product (debug log Worker, roadmap board) |

Developers and coding agents: build, lint and test with `make` (see [AGENTS.md](AGENTS.md)).

## License

[MIT](LICENSE).
