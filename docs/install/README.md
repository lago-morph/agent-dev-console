# Installing the Agent Dev Console

Release 0.2 (the MVP accepted on 2026-12-16, per-origin Connection credentials of 0.1, and the
0.2 changes; upgrading from 0.1: section 7). For
someone who wants to run the console for a small dev team (`docs/00` §22 item 1). The console is a
static configuration console: people define Workers, Prompts, Models, Connections,
GitRepositories, Credentials and Endpoints in a browser; the console writes them as ConfigMaps
plus the generated runtime manifests into a GitOps repository, and ArgoCD applies them to a
cluster that runs kagent and agentgateway. The console does not run agents itself.

This guide covers what the cluster must have, the Helm values to set, the login (OIDC with
Cloudflare or Google), the install, the first sign-in and upgrades. The owner's own install (a
kind cluster behind a Cloudflare tunnel) is the worked example: its platform scripts are in
[`platform/`](../../platform/README.md) and its values in
[`charts/adc/ci/values-mvp.yaml`](../../charts/adc/ci/values-mvp.yaml).

## 1. What you need

**Accounts and machines**

* A Kubernetes cluster (the MVP uses one kind node with Calico on a host with about 8 GB of
  RAM free for the platform; `platform/cluster.sh`).
* A GitHub (or other https git) repository for the console's objects, empty or with an empty
  path, and a token that may push to it.
* An OIDC identity provider for the console login: Cloudflare ("Sign in with Cloudflare") or
  Google (section 4).
* A DNS zone where the console and the external Endpoint host can live, and a way for the
  internet to reach the cluster (the MVP uses a Cloudflare tunnel, so the host opens no port).
* An API key of a model provider. Release 0.2 ships the Anthropic provider only.

**Platform on the cluster** (the versions the console is tested with are pinned in
[`platform/versions.yaml`](../../platform/versions.yaml); use those):

| Piece | What the console needs from it | MVP script |
| --- | --- | --- |
| Gateway API CRDs and agentgateway | the Gateways `adc-ingress`, `adc-egress` and, by default, the edge Gateway `adc-edge` the chart renders (plus a side Gateway such as `adc-internal` where `inbound.<side>.ingress.create` is set); the edge and side Gateways may be any Gateway API implementation or your own Gateway ([integration/ingress.md](integration/ingress.md)) | `platform/gateway` |
| kagent with Substrate | runs the agents; watches the runtime namespace; `trusted-proxy` auth mode; a WorkerPool `kagent-default` in the runtime namespace; Substrate's credential-provider grant for the runtime namespace (`docs/04` §9.5 step 1). The session viewer reads sessions from the kagent controller's A2A port 8083: if NetworkPolicies guard that port, admit the console pods (`app.kubernetes.io/name=adc-console`) | `platform/gateway`, `platform/netpol` |
| A registry the agent nodes pull from | the harness image (below) | `platform/registry` |
| ArgoCD | applies the GitOps repository (the chart creates the AppProject and Application) | `platform/argocd` |
| External Secrets Operator and a secret store | a `ClusterSecretStore` the chart reads the git token and the OIDC client secret from, and writes Credential values to (the MVP: Vault KV v2 as `platform-store`) | `platform/vault`, `platform/eso` |
| cert-manager, DNS | TLS and DNS names for the internal Endpoint side (optional); external-dns for the external hostnames (optional) | `platform/net` |
| An OpenTelemetry Collector | where the console and the proxy send traces and metrics (OTLP gRPC to `telemetry.otlp.endpoint`); both write JSON logs with trace ids to stdout, which the collector reads from the pod logs (e.g. a `filelog` receiver) (optional) | `platform/telemetry` |
| Outbound HTTPS from the proxy (only with the pull-request filter, section 6) | the Inbound Auth Proxy asks the git provider's API (`api.github.com`, `https://<host>/api/v3` for GitHub Enterprise, `api.bitbucket.org`) for a pull request's changed files; if NetworkPolicies or a firewall limit the proxy pods' egress, admit those hosts | — |
| The tunnel or a load balancer | forwards the console host and the external Endpoint host to the Gateway `adc-edge` (port 80 behind the Cloudflare tunnel) | `platform/tunnel` |

The scripts in `platform/` build all of this on kind for the owner's domain (`shareplay.com`).
They are a worked example (also for the test environment), not an installer: in production
every platform piece is provided by your environment, never built by the console (`docs/00` §34
item 4). To reuse them, change the names in each area's `settings.sh` and the secrets under
`~/.secrets/` that `platform/lib.sh` names. `platform/up.sh` builds everything and
`platform/smoke.sh` checks it (want `PLATFORM PASS`).

**Images.** The console and the proxy are built from `cmd/adc-console/Dockerfile` and
`cmd/adc-inbound-proxy/Dockerfile`; the harness image (the agent's container: the kagent
harness plus `curl`, `git`, `jq`) from `images/harness` (`make harness-image`). No images are
published (`docs/00` §34 item 2): build them, then push them to a registry your cluster pulls from (or `kind
load docker-image` the console and proxy on kind). The harness image must be pushed to a
registry Substrate's node daemon can reach and be referenced by digest
(`images/harness/README.md`).

## 2. Values to set

Start from [`charts/adc/ci/values-mvp.yaml`](../../charts/adc/ci/values-mvp.yaml) and change what
is yours. `charts/adc/values.yaml` documents every key; the schema rejects unknown keys.

| Value | What to set |
| --- | --- |
| `global.environment` | `mvp` (strict: digest-pinned harness, no insecure kagent mode) |
| `namespaces.runtime` | the namespace the agents run in, not the release namespace (e.g. `adc-runtime`); `namespaces.labels.runtime` the labels your runtime needs on it |
| `gitops.repoUrl`, `.branch`, `.path` | your GitOps repository (https), branch and the directory the console owns |
| `gitops.credential.externalSecret` | the store, remote key and property of the git token with push rights |
| `auth.oidc.issuerURL`, `.clientID`, `.scopes` | your IdP (section 4) |
| `auth.oidc.clientSecret.externalSecret` | where the client secret is in your secret store |
| `auth.adminSubjects` | the `sub` of each admin (section 5) |
| `auth.oidc.groupsClaim`, `auth.adminGroup` | only if your IdP sends a groups claim: members of `adminGroup` are admins too |
| `endpoints.external.url` | the console's own URL, e.g. `https://console.example.com` |
| `inbound.external.baseUrl` and `.ingress` | the base URL of external Endpoint URLs (`<baseUrl>/<endpoint>/<worker>-<model>`) and, optionally, the Gateway the console attaches its generated route to (e.g. `adc-edge`); leave `baseUrl` empty for no external side. Without `.ingress` (the default) no route is generated: point `baseUrl` at the proxy Service or at your own ingress that forwards to it |
| `inbound.internal.baseUrl` and `.ingress` | the same for callers inside your network; empty for no internal side |
| `inbound.<side>.dns` | optional and informational: who publishes the side hostname (`external-dns` or `none`) and its zone; shown by the settings API, changes nothing in the cluster. The console makes no DNS record: create one record for the console host and one per side hostname (`inbound.<side>.ingress.hostname`), statically or with a controller such as external-dns |
| `ingress.*` | the edge Gateway that carries the console host: `profile: gateway` (or `none` if you route the console host to Service `adc-console` port 8080 yourself). `gateway.create: true` renders `adc-edge` (class `gatewayClassName`, default `agentgateway`; listener port, TLS Secret, empty behind a tunnel; annotations, e.g. the external-dns target); `create: false` attaches the console route to your Gateway `gateway.name` in `gateway.namespace` on listener `gateway.sectionName`, whose listener must admit routes from the release namespace |
| `secrets.storeRef` | the store for Credential values: a `ClusterSecretStore`, or a `SecretStore` that exists under the same name in the release namespace and in `namespaces.runtime`; `create: true` makes the chart create a `ClusterSecretStore` that keeps the values in Secrets of the release namespace instead (only `kind: ClusterSecretStore` is accepted with it) |
| `secrets.remoteKeyPrefix` | the remote key of a new Credential's value is `<remoteKeyPrefix><Credential id>` (default `adc/credentials/`); use a prefix without `/` (e.g. `adc-credentials-`) if your store forbids `/` in key names. Existing Credentials keep their key |
| `console.image`, `adc-inbound-proxy.image`, `runtime.kagent.harness.image` | your images (section 1) |
| `runtime.kagent.namespace`, `.a2aHost` | where kagent runs |
| `telemetry.otlp.endpoint` and `adc-inbound-proxy.telemetry.otlpEndpoint` | your collector (both the same). The console exports over gRPC only: with `telemetry.otlp.protocol: http` or an empty endpoint it exports no traces or metrics and logs a warning at start |
| `models.providers` | the model ids and fields people may choose; remove what you do not offer |
| `defaults.<kind>` | who may create each kind and the permission flags new objects start with (below) |

**Per-kind defaults.** With the shipped defaults users create Workers and Prompts, and admins
create Models, Connections, GitRepositories, Credentials and Endpoints (`adminEdit: true`).
Credentials also start with `adminConnect: true` (`docs/00` §30): only an admin attaches a new
Credential, unless the admin unticks "Admin connect" on it. To let users create Endpoints and
their Credentials, for example, set `defaults.endpoint.permissions.adminEdit` and
`defaults.credential.permissions.adminEdit` (and `.adminConnect`) to `false`.
`defaults.endpoint.internal` / `.external` are the sides a new Endpoint starts with.

**Credentials and who may redirect them (admins, read this).** Only an admin sets, changes or
removes a `secretRef` (a Kubernetes Secret name + key) in a credential slot (`docs/00` §33). But
a user who may edit a Model, Connection or GitRepository (its "Admin edit" unticked) can still
change **where** its credential is sent: the Model's base URL, a Connection origin's URL, the
GitRepository's URL. That includes a `secretRef` or an "Admin relate"-locked credential an admin
set, so such a user can send the secret to a host of their choice. The console does not block
this, by the owner's decision (`docs/00` §34 item 5): it is something admins setting up the
environment must be aware of, not a bug. Keep "Admin edit" ticked on objects whose credential
users must not be able to redirect (the shipped defaults do, for Models, Connections and
GitRepositories).

## 3. Secrets in the store

Put these into the secret store before the install (never into the values file or git):

* the git token (the MVP's remote key `adc/gitops-token`, property `token`);
* the OIDC client secret (`adc/oidc-client-secret`, property `clientSecret`).

Model API keys, Connection tokens and Endpoint secrets are entered later in the console as
Credentials; the console writes them to the store through ESO and only references go to git.

## 4. Login (OIDC)

The console uses the authorization code flow. Register one client at your IdP with the redirect
URI `<endpoints.external.url>/auth/callback`. The console needs only the `sub` claim of the ID
token.

**Cloudflare** ("Sign in with Cloudflare", what the MVP uses): create an OAuth client in the
Cloudflare dashboard (or with the API, as `platform/idp/install.sh` does) with the redirect URI
above, scopes `user-details.read` (Cloudflare adds `openid`), response types `code`, grant
`authorization_code`, client authentication `client_secret_basic`. Values:

```yaml
auth:
  oidc:
    issuerURL: https://dash.cloudflare.com
    clientID: <client id>
    scopes: [openid, user-details.read]   # Cloudflare fails the sign-in with only openid
```

Only members of the Cloudflare account can sign in when the client is private.

**Google** (an example for others; not tested in the MVP acceptance, `docs/00` §26.3 item 7):
in the Google Cloud console, APIs & Services, create an OAuth consent screen, then
Credentials, Create credentials, OAuth client ID, type "Web application", with the redirect URI
above. Values:

```yaml
auth:
  oidc:
    issuerURL: https://accounts.google.com
    clientID: <client id>.apps.googleusercontent.com
    scopes: [openid, email]
```

Google sends no groups claim, so admins come from `auth.adminSubjects`. With an "External"
consent screen in testing mode only the test users you list can sign in.

## 5. Install

```sh
helm install adc charts/adc -n adc-system --create-namespace -f my-values.yaml
```

The release namespace is the console namespace. On start the console checks its values, the
secrets, the git token (clone and push) and the IdP; on an empty repository path it commits
`console/README.md`, the kind directories and an empty routing table, and ArgoCD applies them.
`kubectl -n adc-system get deploy adc-console adc-inbound` should show both available.

**First sign-in and admins.** Open the console URL and sign in. Without your `sub` in
`auth.adminSubjects` you are a user. Your `sub` is `subject` in
`<console URL>/api/v1/me` after you signed in; add it to `auth.adminSubjects` and run
`helm upgrade` (the console reads the ConfigMap `adc-admins`; sign in again).

**First objects.** As admin: a Credential with the model API key, a Model (provider, model,
API endpoint `https://api.anthropic.com`, that Credential), then a Worker with the Model. Its
Runtime Agent `<worker>-<model>` appears in the runtime namespace once ArgoCD synced. An Endpoint
subscribed by the Worker gives the URLs to call it; the Worker page shows them. A Connection
lets the Worker call an outside API: one or more `https://` origins, optional path-prefix and
method rules per origin, and per origin an optional credential (a console Credential or a
Kubernetes Secret name + key, and how it is sent: header or query parameter). The credential is
injected only on requests to its own origin; the agent never sees it. The Connection's
description is put into the agent's system prompt, so write there how to use the API.

## 6. Using the console

* **Roles.** Admins (`auth.adminSubjects`, or `auth.adminGroup`) can do everything; everyone
  else who signs in is a user. The "Admin edit", "Admin connect" and "Admin relate" checkboxes
  next to Save say what users may change or attach. An admin can switch **Act as user** in the
  header to see and use the console with user rights (the API enforces it; commits still name
  the admin).
* **Sessions.** The Worker page has a **Sessions** button: a list of the Worker's agent sessions
  (times, Runtime Agent, Endpoint) for everyone who can view the Worker; people who can edit the
  Worker can open a read-only transcript and download it as JSONL. The console only reads the
  sessions kagent keeps.
* **Pull-request filter.** On a Worker, each GitRepository has a **filter to** path. When one
  is set, the Worker's webhook Endpoints start it only for a newly opened pull request (GitHub
  `pull_request` `opened`, Bitbucket Cloud `pullrequest:created`) of one of the Worker's
  GitRepositories that changes a file under that path (a repository without a path passes any
  file). Other deliveries are acknowledged with `202` and start nothing. The proxy lists the
  changed files with the GitRepository's credential; if it cannot, it answers `502` and the
  provider shows a failed delivery. GitHub is tested; Bitbucket Cloud is built but not tested
  against the live service (Bitbucket Data Center is not supported). A `webhook` Endpoint accepts
  Standard Webhooks, GitHub (`X-Hub-Signature-256`) and, since 0.2, Bitbucket Cloud
  (`X-Hub-Signature: sha256=…`) signatures, all with its one shared secret: enter the
  Endpoint credential's value as the webhook secret at the provider.
* **Credential values.** Anyone who may see a Credential's value can use Display and Copy on its page,
  and Copy next to an Endpoint's credential. Generate makes a random value and asks before it
  replaces one.
* **Phone.** The console works at phone width: below 700 px the navigation becomes a bar above
  the content, form fields stack under their labels and tables scroll.

## 7. Upgrades

```sh
helm upgrade adc charts/adc -n adc-system -f my-values.yaml
```

A pre-upgrade check (`adc-models-check`) fails the upgrade if it would remove a model id, a
field or an allowed value that a Model still uses. `helm` only reports that the hook failed; the
hook Job's log names each Model and what it uses (`kubectl -n adc-system logs
job/adc-models-check`, e.g. `Model fable uses model id anthropic/claude-fable-5-2, which the new
values remove`). Change or delete those Models first. After an upgrade the console regenerates the runtime manifests and commits any
difference. To uninstall: `helm uninstall adc -n adc-system`; the runtime namespace and the
GitOps repository are kept.

**From the MVP to 0.1.** 0.1 no longer reads the Connection-level credential
(`spec.credential`) of the MVP: a stored Connection that still has it is invalid. Before the
upgrade, move each such credential into every origin of its Connection
(`spec.egress.origins[].credential`) with one commit to the GitOps repository, then upgrade
(`docs/00` §31; this is how the owner's MVP install was migrated, bead adc-2l2.12).

**From 0.1 to 0.2.** Check your values file against these changes before `helm upgrade`:

* **`runtime.adapter` is removed** (kagent is the only runtime, `docs/00` §32). A values file
  that still sets it fails the chart schema: delete the key.
* **`secrets.remoteKeyPrefix` now holds the whole key path.** The default changed from `adc/` to
  `adc/credentials/`, which gives the same keys as before. If you set your own prefix, append
  `credentials/` to it (e.g. `team/` becomes `team/credentials/`) to keep new Credentials where
  they were; existing Credentials keep the key recorded in them. `secrets.storeRef.create: true`
  now requires `kind: ClusterSecretStore` (a chart-created `SecretStore` existed only in the
  release namespace, so Model credentials never appeared); an install that used it switches to
  `ClusterSecretStore`, and Credentials created on the old store keep it, so re-create them
  ([integration/secret-store.md](integration/secret-store.md) §2.4, §2.5). The chart-created
  store now admits only the release namespace and `namespaces.runtime` (`spec.conditions`): an
  ExternalSecret of your own in another namespace that used it stops syncing; give it its own
  store.
* **Ingress values.** `ingress.profile` is `gateway` or `none`; `cloudflare-tunnel` still works
  as a deprecated alias of `gateway` (the install notes warn): set `gateway`.
  `ingress.cloudflareTunnel` is withdrawn (cloudflared is the platform's) and fails the render
  with a message: delete the block. The chart no longer has default `inbound.<side>.ingress`
  blocks: without the block no route is generated for that side. If your values set only part
  of a side's block (for example only `hostname`) and took the rest from the 0.1 defaults, write
  the whole block; the 0.1 defaults were `gateway: {name: adc-internal, sectionName: https,
  listenerPort: 443, tls: {secretName: adc-internal-tls}, annotations: {}}` (with
  `create: false`) for the internal side and `gateway: {name: adc-edge, sectionName: https}`
  (with `create: false`) for the external side
  ([integration/ingress.md](integration/ingress.md) §3).
* **Only admins set, change or remove a `secretRef`** (a Kubernetes Secret name + key) in a
  credential slot (`docs/00` §33). A user's save that adds, changes or removes one is refused
  (`403 secretRefAdminOnly`); a `secretRef` already stored stays and is shown read-only, and does
  not block a user's other edits. Users who need a secret use a console Credential, or ask an
  admin.
* **API:** `GET /api/v1/runtime/platform` (E38) and the `harness` field of `GET /api/v1/config`
  are removed (the console API no longer exposes the kagent harness, `docs/00` §34 item 1). The
  harness stays a Helm value (`runtime.kagent.harness`). Scripts that read either must stop.
* **Telemetry:** the console now exports traces and metrics to `telemetry.otlp.endpoint` (OTLP
  gRPC) and writes JSON logs with trace ids to stdout, like the proxy. If NetworkPolicies limit
  the console pods' egress, admit the collector.
* **New:** the pull-request filter (section 6) is off until someone sets a filter-to path; with
  it the proxy needs outbound HTTPS to the git provider's API (section 1).

## 8. Where things are

| What | Where |
| --- | --- |
| every Helm value | `charts/adc/values.yaml` (and `docs/04` §9.1) |
| the owner's MVP platform and its checks | `platform/README.md` |
| the API | `api/openapi.yaml` |
| acceptance of the MVP | `docs/10-mvp-test-plan.md` §7, [acceptance-owner-checklist.md](acceptance-owner-checklist.md), [acceptance-report.md](acceptance-report.md) |
| wiring the console into another environment (interface points, the owner's platform as worked example; for AI agents and their reviewers) | [integration/README.md](integration/README.md) |
| the test environments (clusters, Vault, tunnel, test IdP, demo) | [`docs/test-infrastructure.md`](../test-infrastructure.md) |
| what comes next | [`docs/roadmap.md`](../roadmap.md) |
