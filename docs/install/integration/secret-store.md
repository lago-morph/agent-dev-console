# Secret store

The console keeps secret values in one store behind the **External Secrets Operator (ESO)**.
ESO is its only interface to that store: the console never calls a provider API, not even to
delete (`docs/00` §21.2, FR-240; `docs/04` §3.5). Integrating Vault, AWS Secrets Manager, GCP
Secret Manager, Azure Key Vault or another store therefore needs **no console code**: an ESO
provider, one store object, the values in §3 and the checks in §4.

Sources (they win where this summary differs): `docs/04` §3.5, §4.2.6, §4.4.2 row "Secret
store", §9.1; `docs/06` §3.1, §3.1.1; the code in `pkg/secretstore/eso/credential.go`,
`pkg/secretstore/eso/objects.go`, `pkg/credentials/kubesecret`, `pkg/api/write.go`,
`cmd/adc-console/compose.go`; the chart templates `charts/adc/templates/secretstore.yaml`,
`externalsecrets.yaml`, `argocd.yaml`, `_validate.tpl` and
`charts/adc-inbound-proxy/templates/externalsecret.yaml`.

**Tested:** only the owner's Vault KV v2 store on ESO 2.15 (§6) and the chart's in-cluster store
(`create: true`). Everything said here about other providers is guidance to check against the
ESO provider docs, not a tested claim.

Placeholders: `<console-ns>` is the namespace the chart is installed into (the release
namespace); `<runtime-ns>` is `namespaces.runtime`; `<id>` is a Credential's stable id (a
lowercase UUID, label `console.adc.dev/id`); `<cred>` is its name; `<key>` its remote key
(§2.4).

## 1. What the console expects from the platform

1. **ESO** serving `external-secrets.io/v1` (ExternalSecret, SecretStore, ClusterSecretStore)
   and `external-secrets.io/v1alpha1` (PushSecret). Tested version: the `externalSecrets` pin in
   [`platform/versions.yaml`](../../../platform/versions.yaml) (2.15.0).
2. **ESO may act in every namespace the console uses:** read Secrets in `<console-ns>` (the
   value Secrets it pushes) and create Secrets in `<console-ns>`, `<runtime-ns>` and, for the
   chart's ArgoCD repository Secret, the ArgoCD namespace (§2.3). A default ESO install watches
   all namespaces; a scoped one must cover these.
3. **One store for Credential values**, named by `secrets.storeRef` {`kind`, `name`}, either:
   * a **`ClusterSecretStore`** (recommended). If it has `spec.conditions` (namespace
     selectors), they must admit `<console-ns>` and `<runtime-ns>`; or
   * a namespaced **`SecretStore` that exists under the same name in both `<console-ns>` and
     `<runtime-ns>`**, because the ExternalSecret of a Model's Credential lives in
     `<runtime-ns>` (§2.2). A store in only one namespace makes Model credentials silently
     never appear.

   Or no platform store at all: `create: true` makes the chart create an in-cluster one (§2.5).
4. **The console's own three secrets**, present before the install, either in a store ESO
   reads (default) or as plain Secrets you create (§3.2): the git token, the OIDC client
   secret, the Inbound Auth Proxy's identity signing key ([install guide](../README.md) §3;
   [README](README.md) §4 step 3).
5. **A store that supports what the console's ESO objects do** (checklist below).

### 1.1 Provider checklist (guidance, not tested except Vault)

For a store other than the owner's Vault, check each item on the ESO provider page
(`https://external-secrets.io/latest/provider/<provider>/`) and in the provider's own docs, then
verify with §4 steps 5-10 in a test cluster before relying on it.

| Check | Why |
|---|---|
| ExternalSecret `remoteRef.property` reads one property (JSON key) of an entry | every ExternalSecret reads property `value` (or the property you set for the console's own secrets) |
| PushSecret supported, with `remoteRef.property` | the console pushes the value as property `value` of entry `<key>`; the ExternalSecrets read it back by that property |
| PushSecret `deletionPolicy: Delete` supported and removes the whole entry | Credential delete relies on it; a provider that only removes the property, or soft-deletes, leaves data behind (check recovery windows and soft delete) |
| Key names accept `<remoteKeyPrefix>` + 36 characters of `[0-9a-f-]` | choose the prefix accordingly (§2.4); the defaults of the console's own secrets also contain `/` |
| ESO's identity in the store may read, create, update and delete entries **and their metadata or tags** under the prefix | ESO marks pushed entries `managed-by: external-secrets` and checks the mark before overwriting |
| The store object admits `<console-ns>` and `<runtime-ns>` | item 3 above |

Starting points per provider (unverified; confirm before use):

* **HashiCorp Vault KV v2 (tested):** `/` is fine; the default prefix works. ESO's policy as in
  [`platform/eso/vault-policy-eso.hcl`](../../../platform/eso/vault-policy-eso.hcl): create,
  read, update, delete, list on `<mount>/data/*` and `<mount>/metadata/*`; `delete/*` and
  `destroy/*` are not needed (spike SP-24).
* **AWS Secrets Manager:** names allow `/`, so the default prefix fits. ESO's identity (IRSA,
  Pod Identity or keys) needs at least `GetSecretValue`, `DescribeSecret`, `CreateSecret`,
  `PutSecretValue`, `TagResource` and `DeleteSecret` on the prefix. Secrets Manager deletes with
  a recovery window unless the store disables it (see the ESO AWS provider's settings); a
  re-created Credential gets a new id, so a name in recovery is not reused.
* **GCP Secret Manager:** secret ids allow only letters, digits, `-` and `_`: set
  `remoteKeyPrefix: adc-credentials-` and slash-free keys for the console's own secrets (§3.3).
* **Azure Key Vault:** names allow only letters, digits and `-`: as for GCP. Key Vault keeps
  deleted secrets (soft delete); check the purge settings and whether ESO's Azure provider
  supports `property` on a push.
* **ESO's Kubernetes provider run by the platform** (not the chart's): not supported; use
  `create: true` (§2.5), which the console handles as in-cluster mode.

## 2. What the console produces

### 2.1 Per Credential, store outside Kubernetes (`secrets.storeRef.create: false`)

| Object | Namespace | Made by | Shape |
|---|---|---|---|
| Secret `adc-push-<id>` | `<console-ns>` | the console directly (its only Secret writes; RBAC on `secrets` in `<console-ns>`) | key `value`; label `console.adc.dev/credential=<id>`; written on create and on a value write, deleted with the Credential (`docs/04` §4.2.6) |
| PushSecret `adc-push-<id>` | `<console-ns>` | GitOps commit (`<gitops.path>/generated/`), applied by ArgoCD | `secretStoreRefs: [<storeRef>]`; `selector.secret.name: adc-push-<id>`; **exactly one** `data` entry: `match.secretKey: value`, `match.remoteRef {remoteKey: <key>, property: value}`; `deletionPolicy: Delete`; `updatePolicy: Replace`; annotations `force-sync: "<valueVersion>"`, `argocd.argoproj.io/sync-wave: "-1"`; `refreshInterval` left to ESO's default |
| ExternalSecret `adc-cred-<cred>` | each consumer namespace (§2.2) | GitOps commit | `secretStoreRef: <storeRef>`; `target {name: adc-cred-<cred>, creationPolicy: Owner}`; one `data` entry `secretKey: value`, `remoteRef {key: <key>, property: value}`; annotations `force-sync: "<valueVersion>"`, `argocd.argoproj.io/sync-wave: "0"` |
| Secret `adc-cred-<cred>` | each consumer namespace | ESO, from the ExternalSecret | key `value`; this is what the runtime objects reference |

`<storeRef>` and `<key>` are the Credential's `spec.source.remoteRef` (§2.4). Generated objects
carry the owner labels `app.kubernetes.io/managed-by: adc-runtime-adapter`,
`console.adc.dev/adapter-version`, `console.adc.dev/owner-kind: Credential`,
`console.adc.dev/owner-name: <cred>` (`docs/06` §1.3). Full example:
`pkg/secretstore/eso/testdata/credential-two-namespaces.golden.yaml`.

**Lifecycle** (`docs/06` §3.1.1; verified on Vault in spikes SP-15, SP-24):

* *Create:* the console writes `adc-push-<id>` and commits the PushSecret and the
  ExternalSecrets; ArgoCD applies the PushSecret first (wave -1), ESO pushes the value, then the
  ExternalSecrets (wave 0) read it.
* *New value:* the console rewrites `adc-push-<id>` and bumps `spec.valueVersion`; the commit
  changes `force-sync` on every manifest, so ESO pushes again and every consumer re-reads (ESO
  does not watch the source Secret; without the bump only the default 1 h refresh would pick it
  up). Each push is a new provider version where the provider keeps versions.
* *Delete:* the console deletes `adc-push-<id>` and the commit removes the manifests; when
  ArgoCD prunes the PushSecret, ESO deletes the **whole remote entry** (finalizer
  `pushsecret.externalsecrets.io/finalizer`; if the store is unreachable the PushSecret stays
  terminating until it returns). A Credential in use cannot be deleted.
* The console reads no PushSecret or ExternalSecret status (A-28): a failed push shows only on
  the PushSecret (§4).

### 2.2 Consumer namespaces

An ExternalSecret `adc-cred-<cred>` exists only where a consumer references the Credential with
`credentialRef` (`docs/06` §3.1):

| Consumer | Namespace |
|---|---|
| Model (the runtime reads the key) | `<runtime-ns>` |
| Connection, GitRepository binding, Endpoint | `<console-ns>` |

A `secretRef {name, key}` slot names a Secret the platform provides; the console never reads,
writes or deletes it and produces no ESO object for it.

### 2.3 The console's own secrets (chart)

| Values block | ExternalSecret (= Secret) | Namespace | Secret key | Default remote key / property |
|---|---|---|---|---|
| `gitops.credential` | `adc-gitops-token` (`secretName`) | `<console-ns>` | `token` | `adc/gitops-token` / `token` |
| `gitops.credential`, when `gitops.argocd.repoCredentialSecret.create: true` | `adc-gitops-repo`: the ArgoCD repository Secret (label `argocd.argoproj.io/secret-type: repository`, token as password) | `gitops.argocd.namespace` | `token` | the same entry |
| `auth.oidc.clientSecret` | `adc-oidc-client-secret` (`secretName`) | `<console-ns>` | `clientSecret` | `adc/oidc-client-secret` / `clientSecret` |
| `adc-inbound-proxy.identityJwt.signingKey` | `adc-inbound-identity-key` (`secretName`) | `<console-ns>` | `key` | `adc/inbound-identity-key` / `value` |

Each block's default store is `{kind: ClusterSecretStore, name: platform-store}` (the owner's
name, §6), **not** `secrets.storeRef`: set each block's `storeRef` to your store. A namespaced
`SecretStore` here must exist in that ExternalSecret's namespace (for `adc-gitops-repo`: the
ArgoCD namespace). These ExternalSecrets use ESO's default refresh interval and no force-sync.

### 2.4 Remote key shape

The remote key of a **new** Credential is `<secrets.remoteKeyPrefix><id>`, e.g.
`adc/credentials/0b6f2c1e-8d1a-4b7e-9f3a-5c2d7e8f9a01` with the default prefix
(`pkg/api/write.go`). The prefix holds the whole key path; the console adds nothing. Store and
key are frozen into the Credential's `spec.source.remoteRef` {`storeRef`, `key`} at create
time: changing `secrets.storeRef` or `secrets.remoteKeyPrefix` later affects only new
Credentials, and existing ones keep their store and key (move one by re-creating it).

How the key maps to the store's own names is the provider's business (Vault: the store's `path`
is the KV mount, and ESO strips a leading mount name from the key, §6). The id part is 36
characters of `[0-9a-f-]`, so only the prefix decides whether `/` appears.

### 2.5 In-cluster mode (`secrets.storeRef.create: true`, the chart default)

The chart renders a ServiceAccount, Role and RoleBinding `adc-store` (all verbs on `secrets` in
`<console-ns>`) and a **`ClusterSecretStore <secrets.storeRef.name>`** with ESO's `kubernetes`
provider and `remoteNamespace: <console-ns>`, whose `spec.conditions` admit only `<console-ns>` and
`<runtime-ns>` (the ServiceAccount reads every Secret of `<console-ns>`, so an ExternalSecret in any
other namespace must not use the store; 2026-12-16, release 0.2 security check). Values never leave the cluster: the value Secret
`adc-push-<id>` *is* the stored value. For a Credential on this store the console:

* produces **no PushSecret**;
* points each ExternalSecret at remote key `adc-push-<id>` (property `value`), not at
  `<remoteKeyPrefix><id>`, which is recorded in the Credential but unused (`docs/06` §3.1,
  I-06-8).

The console recognises this mode **only** from `create: true` and a Credential whose store
`kind`/`name` equal `secrets.storeRef` (`cmd/adc-console/compose.go`,
`pkg/secretstore/eso/credential.go`). The chart rejects `create: true` with
`kind: SecretStore` (`_validate.tpl`): a chart-made SecretStore would exist only in
`<console-ns>`. This store does not hold the console's own secrets: without another store,
disable their `externalSecret` blocks and create plain Secrets (§3.2).

## 3. Helm values

### 3.1 The store of Credential values

| Value | Default | Meaning |
|---|---|---|
| `secrets.storeRef.kind` | `ClusterSecretStore` | kind of the store; `SecretStore` only with `create: false` and the both-namespaces rule (§1 item 3) |
| `secrets.storeRef.name` | `adc-store` | name of the store (required) |
| `secrets.storeRef.create` | `true` | `true`: the chart creates the in-cluster store (§2.5); `false`: the platform's store (§2.1) |
| `secrets.remoteKeyPrefix` | `adc/credentials/` | remote key of a new Credential = prefix + id; use a prefix your store's key names accept (e.g. `adc-credentials-` where `/` is not allowed) |

### 3.2 The console's own secrets

Each of `gitops.credential`, `auth.oidc.clientSecret` and (sub-chart)
`adc-inbound-proxy.identityJwt.signingKey` has:

```yaml
secretName: <Secret name>          # defaults in §2.3
externalSecret:
  enabled: true                    # false: no ExternalSecret; create Secret <secretName> yourself
  storeRef: {kind: ClusterSecretStore, name: platform-store}
  remoteKey: <key in your store>
  property: <property of that entry>
```

With `enabled: false`, create the Secret with the key from §2.3 (`token`, `clientSecret`,
`key`) in `<console-ns>` before the install. For `gitops.credential` this also drops the ArgoCD
repository Secret `adc-gitops-repo`: register the GitOps repository in ArgoCD yourself.

### 3.3 Example: an outside store whose key names forbid `/`

```yaml
secrets:
  storeRef: {kind: ClusterSecretStore, name: my-store, create: false}
  remoteKeyPrefix: adc-credentials-
gitops:
  credential:
    externalSecret: {storeRef: {kind: ClusterSecretStore, name: my-store}, remoteKey: adc-gitops-token, property: token}
auth:
  oidc:
    clientSecret:
      externalSecret: {storeRef: {kind: ClusterSecretStore, name: my-store}, remoteKey: adc-oidc-client-secret, property: clientSecret}
adc-inbound-proxy:
  identityJwt:
    signingKey:
      externalSecret: {storeRef: {kind: ClusterSecretStore, name: my-store}, remoteKey: adc-inbound-identity-key, property: value}
```

## 4. How to verify it

All read-only; replace `<ctx>`, `<store>`, `<argocd-ns>` and the namespaces. Never print a
Secret's data.

Before the install:

1. ESO serves the APIs: `kubectl --context <ctx> api-resources --api-group=external-secrets.io`
   lists `externalsecrets`, `pushsecrets`, `clustersecretstores`, `secretstores`.
2. The store is ready: `kubectl --context <ctx> get clustersecretstore <store>` (a
   `SecretStore`: `-n <ns> get secretstore <store>` in both namespaces) shows `READY True`.

After the install:

3. The console's own secrets synced: `kubectl --context <ctx> -n <console-ns> get
   externalsecret` shows `adc-gitops-token`, `adc-oidc-client-secret` and
   `adc-inbound-identity-key` with `STATUS SecretSynced`, `READY True`; likewise
   `kubectl --context <ctx> -n <argocd-ns> get externalsecret adc-gitops-repo`.
4. The console started: its log shows no failed start-up check (`docs/04` §9.5 step 3).

After an admin creates a test Credential and a Model that uses it (console UI), and ArgoCD has
synced:

5. Value Secret: `kubectl --context <ctx> -n <console-ns> get secret -l
   console.adc.dev/credential` lists `adc-push-<id>`.
6. Outside store only: `kubectl --context <ctx> -n <console-ns> get pushsecret adc-push-<id>`
   is `Ready True` (reason `Synced`). `Errored` carries only a generic message ("set secret
   failed"); the ESO controller log names the provider's error.
7. Consumer: `kubectl --context <ctx> -n <runtime-ns> get externalsecret adc-cred-<cred>` is
   `SecretSynced`, and `kubectl --context <ctx> -n <runtime-ns> get secret adc-cred-<cred> -o
   json | jq '.data | keys'` prints `["value"]` (keys only).
8. In the store (with the provider's tool, without printing the value): an entry at `<key>`
   with the one property `value`, marked as managed by external-secrets.
9. New value: write a new value in the UI; after the sync, the `force-sync` annotation of the
   PushSecret and the ExternalSecret equals the Credential's `valueVersion` and both are ready
   again.
10. Delete (the test Credential, once nothing uses it): after ArgoCD prunes, the PushSecret is
    gone and the entry no longer exists in the store. A PushSecret stuck in `Terminating` means
    the store is unreachable or denied the delete (ESO controller log).

## 5. Not supported

* A store **without ESO**, or the console calling a provider API.
* More than one store for new Credentials at a time (one `secrets.storeRef`; older Credentials
  keep the store they were created with).
* Importing existing store entries as Credentials: a value that already exists is used through
  a `secretRef` slot (import is the idea adc-dqr.13).
* Two PushSecrets on one entry (ESO does not detect it; the console generates one per entry).
* A namespaced `SecretStore` with `create: true` (the chart refuses it), or in only one of the
  two namespaces.
* ESO's Kubernetes provider as a platform store with `create: false` (§1.1).
* Push or sync status in the console UI: check it with kubectl (§4).
* Any provider other than Vault KV v2 as a tested setup (§1.1 is guidance).

## 6. The owner's platform (worked example)

From [worked-example.md](worked-example.md) and `platform/README.md`; the only tested setup.

* **Store:** Vault 2.2.2 in the cluster (`http://vault.vault.svc:8200`), KV v2 mounted at
  `adc/` ([`platform/vault/`](../../../platform/vault/)).
* **ESO:** 2.15.0 in namespace `external-secrets`, with
  [`ClusterSecretStore platform-store`](../../../platform/eso/cluster-secret-store.yaml):
  provider `vault`, `path: adc`, `version: v2`, Kubernetes auth (mount `kubernetes`, role
  `eso`, service account `external-secrets/external-secrets`, audience `vault`), policy
  [`eso`](../../../platform/eso/vault-policy-eso.hcl).
* **Values** ([`charts/adc/ci/values-mvp.yaml`](../../../charts/adc/ci/values-mvp.yaml)):
  `secrets.storeRef: {kind: ClusterSecretStore, name: platform-store, create: false}`;
  `remoteKeyPrefix` not set (default `adc/credentials/`); the `externalSecret` blocks name
  `platform-store` with keys `adc/gitops-token` (`token`), `adc/oidc-client-secret`
  (`clientSecret`) and, from the sub-chart default, `adc/inbound-identity-key` (`value`).
* **Keys in Vault:** a Credential's value is the KV entry `adc/credentials/<id>` (API path
  `adc/data/credentials/<id>`), property `value`; ESO strips the leading `adc/` because the
  store's `path` is `adc`. The console's own secrets are the entries `adc/gitops-token`,
  `adc/oidc-client-secret` and `adc/inbound-identity-key`, written by
  `platform/argocd/put-gitops-token.sh`, `platform/idp/install.sh` and
  `platform/vault/install.sh`.
* **Checks:** [`platform/eso/smoke.sh`](../../../platform/eso/smoke.sh) (store ready, pull,
  push, delete, and Vault's audit log of what ESO did); `test/smoke/s1/40-credentials.sh` for
  Credentials through the console.

To replace Vault: keep §1-§4, swap the store object and ESO's identity in the store, and change
the names in the row "`platform-store`, Vault mount `adc/`, role and policy `eso`" and the row of
the Vault keys in [worked-example.md](worked-example.md) §2.
