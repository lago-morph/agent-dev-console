# Dev cluster: kind + Calico + Vault behind a Cloudflare tunnel

The MVP's dev cluster (docs/00-inputs.md §21.2, §21.6): a local kind cluster on the owner's
ai-sandbox host, with HashiCorp Vault reachable at **https://vault.shareplay.com** through a
Cloudflare tunnel. The owner logs in to Vault with **"Sign in with Cloudflare"** (Vault's OIDC
auth method, issuer `https://dash.cloudflare.com`), not Cloudflare Zero Trust / Access.

No secret is in this directory or printed by its scripts. Secrets live on the host only:
`~/.secrets/cloudflare` (API token, account id; the owner's) and
`~/.secrets/agent-dev-console/vault` (Vault's master secrets, written by `vault-init.sh`).

## What it creates

| Where | What | Script |
| --- | --- | --- |
| Docker | kind cluster `agent-dev-console-dev` (context `kind-agent-dev-console-dev`), one node, default CNI off, pod subnet 10.244.0.0/16, service subnet 10.96.0.0/12 | `cluster.sh`, `kind-config.yaml` |
| cluster | Calico (tigera operator; VXLAN, no BGP; API server, Goldmane, Whisker) | `cluster.sh`, `calico-installation.yaml` |
| ns `vault` | Vault, one server, integrated raft storage on a 5 Gi PVC (`standard`, local-path), UI on, agent injector off | `vault.sh`, `vault-values.yaml` |
| host | `~/.secrets/agent-dev-console/vault`: `vault operator init -format=json` output (5 unseal keys, threshold 3, root token); dirs 700, file 600 | `vault-init.sh` |
| Vault | KV v2 engine at `adc/`; policy `admin` (all paths, sudo) | `vault-configure.sh`, `admin-policy.hcl` |
| Cloudflare | remotely-managed tunnel `agent-dev-console-dev`; ingress `vault.shareplay.com` -> `http://vault.vault.svc:8200`, catch-all `http_status:404`; DNS `vault.shareplay.com` proxied CNAME to `<tunnel-id>.cfargotunnel.com` | `tunnel.sh` |
| ns `cloudflared` | Secret `cloudflared-token` (from the API, never in git) and Deployment `cloudflared` (2 replicas) | `tunnel.sh`, `cloudflared.yaml` |
| Cloudflare | OAuth client `agent-dev-console-dev-vault` (confidential, `client_secret_basic`, code flow, scope `user-details.read` + `openid`), redirect URIs `https://vault.shareplay.com/ui/vault/auth/oidc/oidc/callback` and `http://localhost:8250/oidc/callback`. Registered like `@lago-morph/prototype-framework`'s `cloudflare-setup` registers its sign-in clients (`POST /accounts/<id>/oauth_clients`) | `vault-oidc.sh` |
| Vault | auth method `oidc/` (listed on the UI login page), config: discovery `https://dash.cloudflare.com`, the client id + secret (secret straight from the create answer), `default_role=owner`; role `owner`: `user_claim=sub`, `bound_subject` = the account's Super Administrator user id, `bound_audiences` = client id, policy `admin`, TTL 8h (max 24h), `verbose_oidc_logging=true` | `vault-oidc.sh` |

Vault 2.x also shows a built-in `agent-registry/` mount; it is Vault's own, not ours.

## Spike environment (platform/)

`up.sh` also installs the spike environment (bead adc-6qj.2). Each area has its own
`install.sh` (idempotent), `smoke.sh` (PASS/FAIL per check) and README with versions and names:

| Area | Contents | README |
|---|---|---|
| net | MetalLB (pool 172.18.250.0/26), BIND9 for int.shareplay.com (TSIG), CoreDNS forward, external-dns internal (RFC 2136) and external (Cloudflare), cert-manager with ClusterIssuers adc-private-ca, letsencrypt-cloudflare(-staging) | [platform/net](platform/net/README.md) |
| gateway | Gateway API v1.7.0, agentgateway v1.8.1 (Gateways adc-edge, adc-internal, adc-ingress, adc-egress in adc-system), kagent v1.1.0-beta1 (trusted-proxy, watching adc-runtime) | [platform/gateway](platform/gateway/README.md) |
| eso | External Secrets Operator 2.15.0, ClusterSecretStore adc-store -> Vault KV v2 (Kubernetes auth role eso), Vault file audit device, Anthropic key at adc/platform/anthropic | [platform/eso](platform/eso/README.md) |
| otel | OpenTelemetry Collector (otel-collector.otel.svc:4317/4318) with file exporters | [platform/otel](platform/otel/README.md) |
| stubs | echo-origin, stub-llm, agent-recorder, a2a-caller, hook-sender, stub-mcp in adc-stubs (sources in test/stubs/) | [platform/stubs](platform/stubs/README.md) |

Smoke all areas: `for a in net gateway eso otel stubs; do deploy/dev-cluster/platform/$a/smoke.sh; done`.
Known platform findings are in each area's README (e.g. the external-dns tunnel target
annotation is read from the Gateway only; Substrate needs a namespace policy for adc-runtime).

## Wildcard certificate *.int.shareplay.com (bead adc-6qj.3, 00 §21.5)

- Certificate `adc-system/adc-internal-tls`, dnsNames `*.int.shareplay.com`, ClusterIssuer
  `letsencrypt-cloudflare` (Let's Encrypt production, ACME DNS-01 through the Cloudflare zone
  shareplay.com). Created by `platform/gateway/install.sh https`; it is the `https` listener
  certificate of Gateway `adc-internal`. Staging (`letsencrypt-cloudflare-staging`) was proven first
  by `platform/net/smoke.sh`.
- Verified 2026-12-12: issuer `C=US, O=Let's Encrypt, CN=YR1`; from a pod,
  `curl --resolve x.int.shareplay.com:443:172.18.250.1 https://x.int.shareplay.com/` gives
  "SSL certificate verify ok" (HTTP 404 because no route matches).
- Split horizon: `int.shareplay.com` is served only by the in-cluster BIND (not delegated
  publicly). DNS-01 still works because the `_acme-challenge.int.shareplay.com` TXT goes into the
  public Cloudflare zone; cert-manager runs with `--dns01-recursive-nameservers-only` and public
  resolvers so its own check does not hit the in-cluster BIND (see platform/net/README.md).
- Renewal: cert-manager renews 30 days before expiry (notAfter 2027-03-12, renewal 2027-02-10).
- Token: Secret `cert-manager/cloudflare-api-token` (key `api-token`), created by
  `platform/net/install.sh` from `~/.secrets/cloudflare`. To rotate: update `~/.secrets/cloudflare`
  and rerun `platform/net/install.sh` (also refreshes the external-dns copy). The current token is
  account-wide; a token with only Zone:DNS:Edit + Zone:Read on shareplay.com is enough (owner's
  decision).

## Versions

| Component | Version |
| --- | --- |
| kind node image | `kindest/node:v1.37.0` (the ai-sandbox pin, `ai-sandbox-kind-image`); kind 0.33.0 |
| Calico | v3.33.1 (manifests from `projectcalico/calico` at that tag) |
| Vault Helm chart | `hashicorp/vault` 0.35.0 (`https://helm.releases.hashicorp.com`) |
| Vault | 2.2.2 (OSS, the chart's app version) |
| cloudflared | `cloudflare/cloudflared:2026.12.0` |

The pins are in `lib.sh`.

## Create or converge

```sh
deploy/dev-cluster/up.sh
```

runs, in order: `cluster.sh`, `vault.sh`, `vault-init.sh`, `vault-unseal.sh`,
`vault-configure.sh`, `tunnel.sh`, `vault-oidc.sh`. Each one is idempotent and can be run
alone. Requirements: the host's kind, kubectl, Docker and `/usr/local/bin/helm`; `jq`, `curl`;
`~/.secrets/cloudflare` with `CLOUDFLARE_API_TOKEN` and `CLOUDFLARE_ACCOUNT_ID`, the token
allowed Cloudflare Tunnel Edit, DNS Edit on `shareplay.com`, OAuth client write and account
member read. Scripts always pass `--context kind-agent-dev-console-dev` and never switch the
current context (`kind create cluster` itself sets it once, at creation).

Rerunning `vault-oidc.sh` sets `verbose_oidc_logging` back to true unless run with
`VERBOSE_OIDC_LOGGING=false`. It keeps the OAuth client as long as Vault's `auth/oidc/config`
names a live client called `agent-dev-console-dev-vault`; otherwise it deletes clients of that
name and registers a new one (a client's secret is only shown once, at creation).

### Recreate from nothing

```sh
kind delete cluster --name agent-dev-console-dev
mv ~/.secrets/agent-dev-console/vault ~/.secrets/agent-dev-console/vault.$(date +%Y%m%d%H%M%S)
deploy/dev-cluster/up.sh
```

Deleting the cluster destroys Vault's data; the old master secrets are then useless
(`vault-init.sh` refuses to overwrite them, so move them aside). The Cloudflare tunnel and DNS
record are reused (found by name); the OAuth client is replaced because the new Vault does not
hold its secret. Vault's new initial root token is in the new file.

## After a restart: unseal

Vault seals itself whenever its pod restarts (also after a Docker or host restart). Then
`https://vault.shareplay.com/v1/sys/health` answers 503 with `"sealed":true` and the pod is not
Ready. Unseal with:

```sh
deploy/dev-cluster/vault-unseal.sh
```

It reads the first 3 unseal keys from `~/.secrets/agent-dev-console/vault` and passes each to
Vault on stdin (`vault write sys/unseal key=-` in `vault-0`); only progress is printed.

## UI default login method

Vault OSS 2.2.2 has no setting for the UI's default login method: `sys/config/ui/login/default-auth`
is Enterprise-only (`404 unsupported path` here). Instead `oidc/` is tuned with
`listing_visibility=unauth`, so the login page lists it; choose **OIDC**, leave the role empty
(the default role is `owner`) and press **Sign in with OIDC Provider**.

## Owner steps remaining

1. **First login, in a browser:** open https://vault.shareplay.com/ui/, method OIDC, role empty,
   Sign in with OIDC Provider; sign in on Cloudflare's page and allow the app. (From a shell with
   the vault CLI instead: `VAULT_ADDR=https://vault.shareplay.com vault login -method=oidc -path=oidc`,
   which uses the `http://localhost:8250/oidc/callback` redirect.)
2. **Confirm `sub` == `bound_subject`.** The role binds the `sub` claim to the account's Super
   Administrator user id (from `GET /accounts/<id>/members`). If the login is refused with a
   `sub` mismatch, the claim differs from the member user id: read the logged claims with
   `kubectl --context kind-agent-dev-console-dev -n vault logs vault-0 | grep -i oidc` (verbose
   logging is on) and set `bound_subject` to the `sub` seen there.
3. **Turn verbose logging off** once logged in (it can log tokens/claims):
   `vault write auth/oidc/role/owner verbose_oidc_logging=false` (as the owner, or with the root
   token), or rerun `VERBOSE_OIDC_LOGGING=false deploy/dev-cluster/vault-oidc.sh`.
4. **Decide about the initial root token.** With OIDC working the owner has the `admin` policy;
   the root token can be revoked (`vault token revoke -self` while using it). The scripts
   `vault-configure.sh` and `vault-oidc.sh` use it: after revoking, generate a new one when
   needed with `vault operator generate-root` (the unseal keys suffice) and update the
   `root_token` field of `~/.secrets/agent-dev-console/vault`.

## Auto-unseal (host)

The dev and MVP Vaults hold only development data, so the owner approved automatic unsealing
(2026-12-14). A systemd user timer runs `deploy/dev-cluster/vault-unseal.sh` and
`platform/vault/unseal.sh` from the main checkout every 2 minutes (both are idempotent and print
no key). Install:

```sh
cp deploy/dev-cluster/systemd/adc-vault-unseal.* ~/.config/systemd/user/
systemctl --user daemon-reload && systemctl --user enable --now adc-vault-unseal.timer
```
