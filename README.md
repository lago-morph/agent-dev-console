# Agent Dev Console

**A usability layer over [kagent](https://kagent.dev) that makes developing triggered AI agents
on Kubernetes simpler: a web console where a small dev team sets up what each agent may call,
with which credentials, on which model, and how the outside world can reach it. Without writing
YAML and without putting a secret in git.**

> **Status: release 0.2, in active early development.** 0.1 was the MVP the owner accepted on
> 2026-12-16, plus per-origin Connection credentials; 0.2 adds a pull-request path filter for
> webhooks, console telemetry, cleaner interface points and an integration guide for other
> environments. It is tested on one platform (a kind cluster behind a Cloudflare tunnel). No
> container images are published (the Dockerfiles to build them are provided), and APIs and
> stored formats may still change. See the [roadmap](docs/roadmap.md) for what comes next.

## The picture

![Agent Dev Console architecture: Endpoints, Prompts, Worker, Model, Connection, GitRepository and Credential inside the agent runtime; external triggers and remote harnesses call in, external services, inference providers, git remotes and a secrets provider are reached out](docs/agent-dev-console-architecture.png)

Everything inside the blue box is an object you define in the console; the console turns them
into the agent runtime (kagent) for you.

* A **Worker** is the agent. It is built from **Prompts** and uses one or more **Models**.
* **Calling in:** callers reach a Worker only through an **Endpoint**. An external trigger
  (a webhook, a script, a CI job) calls it over REST; a remote harness such as an interactive
  coding agent talks to it over A2A.
* **Calling out:** a Worker reaches the outside world only through what is attached to it.
  **Connections** to external services, **Models** to inference providers, **GitRepositories**
  to git remotes. Nothing else is reachable.
* **Credentials** are used by Endpoints, GitRepositories, Connections and Models. Their values
  live in a secrets provider (for example AWS Secrets Manager or Vault, through the External
  Secrets Operator), never in git or in the agent.
* Coming soon, as objects of their own: Skill, MCPServer, CronJob (scheduled runs) and
  Context.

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
  (Standard Webhooks, GitHub and, since 0.2, Bitbucket Cloud signatures) give each Worker
  internal and external URLs. An Inbound Auth Proxy authenticates every call before it reaches
  the agent.

The console is a *setup* tool. It does not run agents or chat with them; kagent does that.
kagent (and agentgateway, ArgoCD, the External Secrets Operator) are supplied by the platform the
console is installed on; the console does not bundle or control them. One goal is to make
kagent's own UI unnecessary for developers.

## What it includes

* Console UI and REST API for all seven object kinds. OIDC sign-in (Cloudflare tested; Google
  described). Dark mode. A usable layout at phone width.
* **kagent** as the runtime (with agentgateway for egress and inbound routing), hidden behind the
  console's own objects: one Runtime Agent per Worker and Model. Anthropic models, with model
  fields defined in the Helm values.
* Connections with several origins, optional path/method rules and a credential per origin.
* Endpoints with internal and external sides, served by the Inbound Auth Proxy.
* A **"filter to" path** per GitRepository on a Worker (new in 0.2): a webhook starts the Worker
  only for a newly opened pull request that changes a file under that path (GitHub tested;
  Bitbucket Cloud built but not tested against the live service).
* A read-only **session viewer** per Worker. Anyone who can view the Worker sees the session
  list. People who can edit the Worker can open a transcript or download it as JSONL.
* An admin **"Act as user"** switch, so admins can see the console as a user sees it.
* Credentials created by admins start as "Admin connect" (only admins attach them), and only
  admins may point a credential slot at a Kubernetes Secret (0.2).
* A Helm chart (`charts/adc`) that also renders the edge Gateway and console route (any Gateway
  API implementation, or your own Gateway), the agentgateway Gateways, the ArgoCD Application
  and the External Secrets wiring. The console and the proxy export traces and metrics over
  OTLP and write JSON logs (the console's export is new in 0.2).
* An **[integration guide](docs/install/integration/README.md)** (0.2) that maps the interface
  points (secret store, ingress, DNS, ...) for an AI agent wiring the console into another
  environment, with the owner's platform as the worked example and untested recipes for AWS and
  others.

Not included: other runtimes (kagent is the only one), model providers other than Anthropic,
published images (none are planned: build them from the provided Dockerfiles), and production
hardening beyond the tests. The [roadmap](docs/roadmap.md) lists the ideas for later releases.

## Adopting it

You need a Kubernetes cluster with kagent, agentgateway, ArgoCD, the External Secrets Operator
and a secret store, an OIDC provider, a GitOps repository and a model API key. The
**[installation guide](docs/install/README.md)** walks through the platform, the Helm values,
the login, the install, the first objects and the upgrade notes. The owner's own test platform
is scripted in [`platform/`](platform/README.md) as a worked example, not an installer. To wire the console into another environment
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
| [`platform/`](platform/README.md) | Scripts that build the owner's test platform on kind (a worked example) |
| `test/` | Stubs, cluster smoke tests and acceptance checks |
| [`util/`](util/README.md) | Owner utilities outside the product (debug log Worker, roadmap board) |

Developers and coding agents: build, lint and test with `make` (see [AGENTS.md](AGENTS.md)).

## License

[MIT](LICENSE).
