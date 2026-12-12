# SP-15 — ESO fields of the generated manifests, Kubernetes-backed store key mapping

Bead adc-6qj.12 · `09` §B SP-15 (V-1, `06` I-06-8, `04` I-12) · `07` §6 row SP-15 · run 2026-12-12 (UTC)

## Versions

| Component | Version (evidence) |
|---|---|
| ESO | `ghcr.io/external-secrets/external-secrets:v2.15.0` (controller, webhook, cert-controller; Helm chart `external-secrets-2.15.0`) |
| Served APIs | `ExternalSecret` / `SecretStore` / `ClusterSecretStore`: `external-secrets.io/v1` only (v1beta1 apply → `no matches for kind "ExternalSecret" in version "external-secrets.io/v1beta1"`); `PushSecret`: `v1alpha1` only |
| Vault | `hashicorp/vault:2.2.2`, KV v2 mount `adc`, store `ClusterSecretStore adc-store` (`path: adc`) |
| Kubernetes | kind, v1.37.0 |

## How to re-run

`./run.sh` (idempotent: deletes namespaces `spike-sp15`, `spike-sp15-src` and Vault entries
`adc/spikes/sp15/*` first; cleans up at the end, `KEEP=1` keeps them). Manifests in `manifests/`:

| File | What |
|---|---|
| `10-es-vault-docshape.yaml` | `06` §9.1 / §9.3 Credential ExternalSecret, copied verbatim (labels from `06` §1.3) |
| `11-es-vault-property.yaml` | `remoteRef.property` absent / unknown |
| `12-es-vault-template.yaml` | `target.template.data` with `b64enc` (default mergePolicy and `Merge`) |
| `13-es-vault-gateway.yaml` | `06` §2.4 `<a>-gw-token` and `adc-gwkeys-<c>` |
| `20-k8s-store.yaml`, `21-es-k8s.yaml` | Kubernetes-backed store: namespaced `SecretStore` (kubernetes provider, `remoteNamespace: spike-sp15-src` = "console namespace" with `adc-push-<cred-id>`) and three key mappings |
| `30-pushsecret-vault.yaml` | `06` §3.1.1 store outside Kubernetes: Secret `adc-push-<cred-id>` + `PushSecret adc-push-<cred-id>` + consumer `ExternalSecret adc-cred-<cred>` |

Deviation from the docs (isolation only): `secrets.remoteKeyPrefix` = `adc/spikes/sp15/` instead
of `adc/`, so remote keys are `adc/spikes/sp15/credentials/<id>`; credential names/ids are `sp15-*` / `c-sp15*`.

Full output of the last run: 0 failures (trimmed evidence below; the log line ids are the case ids).

## Questions → observed facts

### Q1. Are the ExternalSecret fields the docs generate accepted by v1? Any ignored or renamed?

**All accepted, none ignored or renamed.** Every manifest (ES v1, SecretStore v1, PushSecret
v1alpha1) passes `kubectl apply --dry-run=server --validate=strict` (strict = unknown fields are
errors). The `06` §9.1 shape syncs as is:

```
PASS C01 all manifests accepted with --validate=strict (no unknown/renamed fields)
PASS C02 06 §9.1 shape (key adc/<prefix>credentials/<id>, property value) Ready (True)
OBSERVED C02 ES defaults: {"refreshInterval":"1h0m0s","refreshPolicy":null,
  "target":{"creationPolicy":"Owner","deletionPolicy":"Retain","name":"adc-cred-sp15-webhook"}, ...}
```

Defaults filled in by the API server: `refreshInterval: 1h0m0s`, `target.creationPolicy: Owner`
(so the explicit `creationPolicy: Owner` in `06` §9.1 is redundant but harmless),
`target.deletionPolicy: Retain`; `refreshPolicy` stays unset (behaves as periodic).

### Q2. What does the materialised Secret look like?

```
PASS C02 materialised Secret keys (["value"])
PASS C02 value verbatim (no encoding added) (whsec_sp15+test/value==1)
PASS C02 type (Opaque)
PASS C02 owner (["ExternalSecret/adc-cred-sp15-webhook/controller=true"])
OBSERVED C02 Secret labels: {"app.kubernetes.io/managed-by":"adc-runtime-adapter", "console.adc.dev/...",
  "reconcile.external-secrets.io/created-by":"<hash>","reconcile.external-secrets.io/managed":"true"}
OBSERVED C02 Secret annotation keys: ["force-sync","kubectl.kubernetes.io/last-applied-configuration",
  "reconcile.external-secrets.io/data-hash"]
```

* Name = `target.name`, one key per `data[].secretKey`, value byte-identical to the Vault
  property (`+`, `/`, `=` untouched), `type: Opaque`, controller ownerReference to the ES.
* **ESO copies the ExternalSecret's labels and annotations onto the Secret** (incl. `force-sync`
  and `kubectl.kubernetes.io/last-applied-configuration`; no value is in them). Consequence to
  check in the ArgoCD spike: ArgoCD tracking labels/annotations on the ES would be copied too.
* Gateway objects (`06` §2.4) work as designed: `<a>-gw-token` → `{"token": …}`;
  `adc-gwkeys-<c>` with one `data[]` entry per Runtime Agent → one key per agent
  (`{"sp15-alpha":"tok-alpha-1","sp15-beta":"tok-beta-1"}`, C05).

### Q3. `remoteRef.property`

* `property: value` → that property's value (C02).
* property absent → the **whole entry as JSON** (`{"value":"…"}`) — Vault and Kubernetes store alike (C03a, C07d). So `property` is required in the generated manifests.
* unknown property → ES `Ready=False`, reason `SecretSyncedError`; controller error
  `cannot find secret data for key: "username"` (C03b). The Secret is not created.

### Q4. `target.template.data` with `b64enc` — double encoding?

**No double encoding.** The template output is the Secret's (decoded) value; Kubernetes' own
base64 of `.data` is the only other layer:

```
PASS C04a b64enc encodes once (decoded Secret value = base64(value))
PASS C04b basic: printf + b64enc   ('{{ printf "x-access-token:%s" .value | b64enc }}' = base64("x-access-token:"+value))
PASS C04d default mergePolicy (Replace): only template keys (["b64","basic","raw"])
PASS C04e mergePolicy Merge keeps data keys (["b64","value"])
```

With the default `mergePolicy: Replace` the `data[]` keys are **not** in the Secret unless the
template lists them. (The docs no longer generate templates — DM-Q-24 — so this only matters if
the `00` §20.12 / Q-59 git-basic question is solved with an ESO template.)

### Q5. `refreshInterval` and `force-sync`

* Default `refreshInterval` 1h: a Vault change without a bump is not picked up (C06a, 30 s).
* **The annotation name `force-sync` is not special in ESO 2.15.** ESO re-reads when the ES's
  metadata hash changes (`status.syncedResourceVersion` = `<generation>-<hash of labels+annotations>`;
  `generation` stays 1). Changing `force-sync` triggers a re-read within ~0.1–0.8 s (C06c,
  done with `kubectl apply` of the manifest, i.e. GitOps-style); re-applying the same value does
  nothing (C06b); **any** other annotation or label change triggers it too (C06d, C06e).
  So `force-sync: "<valueVersion>"` works as designed, and the name is a convention.
* Kubernetes-backed store: same — a changed source Secret is not seen until the bump (C07e,
  C07f).

### Q6. Key mapping for a Kubernetes-backed store (I-06-8, `04` I-12)

```
OBSERVED C07b controller error: ... (key: adc/credentials/c-sp15k), err: invalid resource name
  "adc/credentials/c-sp15k": [may not contain '/']
PASS C07c key = value Secret name adc-push-<id>, property = data key ({"value":"sp15-k8s-value-1"})
```

Kubernetes provider: `remoteRef.key` = **name of a Secret** in the store's `remoteNamespace`
(used verbatim, no prefix stripping, `/` rejected), `remoteRef.property` = **data key** in it.
The doc key `<prefix>credentials/<id>` cannot work. The working mapping is
`remoteRef: {key: adc-push-<cred-id>, property: value}` with the store's `remoteNamespace` =
`<console-ns>` — i.e. the consumer ExternalSecret reads the console's value Secret directly.
`04` I-12's proposed mapping "→ Secret `adc-cred-<name>`" is wrong: `adc-cred-<cred>` is the
*materialised* Secret (in `<console-ns>` it is also the target of the Endpoint/binding
ExternalSecret); the source must be `adc-push-<cred-id>`.

### Q7. Which mapping does the MVP need?

MVP = Vault through `adc-store` (`00` §21.2), a store outside Kubernetes. Mapping as documented:
`remoteRef: {key: adc/credentials/<id>, property: value}`; ESO strips the leading `adc/`
(store `path: adc`), so the Vault path is `adc/data/credentials/<id>` (C08b: PushSecret
`remoteKey: adc/spikes/sp15/credentials/c-sp15p` landed at mount `adc`, path
`spikes/sp15/credentials/c-sp15p`, data `{"value": …}`). The Kubernetes-backed mapping is **not
needed for the MVP**.

### Q8. PushSecret shape (V-1 part; deletion semantics are SP-24's)

Accepted v1alpha1 shape (`manifests/30-pushsecret-vault.yaml`):

```yaml
apiVersion: external-secrets.io/v1alpha1
kind: PushSecret
metadata: {name: adc-push-<cred-id>, namespace: <console-ns>}
spec:
  deletionPolicy: Delete                 # default None
  secretStoreRefs: [{kind: ClusterSecretStore, name: adc-store}]   # list (plural)
  selector: {secret: {name: adc-push-<cred-id>}}
  data:
  - match:
      secretKey: value
      remoteRef: {remoteKey: adc/credentials/<cred-id>, property: value}
```

Defaults: `refreshInterval: 1h0m0s`, `updatePolicy: Replace`. Status:
`Ready=True reason Synced`, `status.syncedPushSecrets["ClusterSecretStore/adc-store"]["<remoteKey>/<property>"]`.
Vault entry gets `custom_metadata {"managed-by":"external-secrets"}`. The consumer
ExternalSecret reads the pushed value (C08c). Deleting the PushSecret with `deletionPolicy:
Delete` removed the Vault entry (C09; details SP-24).

**Finding that affects the design (value update):**

```
OBSERVED C08e source Secret changed: NOT pushed within 60 s (PushSecret refreshInterval default 1h; no Secret watch)
PASS     C08f PushSecret annotation bump pushes the new value after 0.4s
OBSERVED C08g bump ExternalSecret then PushSecret: Vault=sp15-pushed-value-3 consumer=sp15-pushed-value-2 (stale)
OBSERVED C08h bump PushSecret then ExternalSecret: Vault=sp15-pushed-value-4 consumer=sp15-pushed-value-4
```

* ESO does **not** push when the source Secret `adc-push-<cred-id>` changes; it pushes on
  PushSecret create, metadata/spec change, or after `refreshInterval` (1h). `06` §3.1.1 commits
  the PushSecret manifest only "on create", so a value update would reach Vault up to 1 h late.
  The PushSecret needs the same `force-sync: "<valueVersion>"` annotation as the ExternalSecrets
  (or a short `refreshInterval`).
* Even then the order matters: if the consumer ExternalSecret re-reads before the PushSecret has
  pushed, the consumer keeps the **old** value until the next bump or its 1 h refresh (C08g).
  PushSecret-first worked in the trials (C08h) but the two controllers are independent; ordering
  in one ArgoCD sync is not guaranteed by ESO.

## Conclusion

The ExternalSecret shape of `06` §3.1 / §9.1 / §9.3 / §2.4 is valid ESO 2.15 `v1` and produces
the intended Secret (`value` key, verbatim value, Opaque, owned). `remoteRef.property` must be
set. `force-sync: "<valueVersion>"` triggers a re-read within a second (any metadata change does).
`b64enc` in a template encodes once. For a Kubernetes-backed store the key must be the value
Secret's name `adc-push-<cred-id>` (+ `property: value`), not `<prefix>credentials/<id>`; the MVP
(Vault) keeps `adc/credentials/<id>`. For Vault, value **updates** need the PushSecret to be
bumped too, and pushed before the consumers re-read.

## Can now be written

* `06` V-1 → resolved: `external-secrets.io/v1` for ExternalSecret/SecretStore/ClusterSecretStore,
  `v1alpha1` for PushSecret; fields as in §3.1/§9.1 accepted; `creationPolicy: Owner` is the default;
  `refreshInterval` default 1h; annotation `force-sync` (convention; any ES metadata change
  re-reads); no template in generated manifests; Secret gets the ES labels/annotations copied.
* `06` §3.1.1 / `04` C5 PushSecret shape: as in Q8 (`secretStoreRefs` list, `selector.secret.name`,
  `data[].match.{secretKey, remoteRef.{remoteKey, property}}`, `deletionPolicy: Delete`), plus
  annotation `force-sync: "<valueVersion>"` regenerated on every value write (manifest changes in
  the write commit, not only on create).
* `06` I-06-8 / `04` I-12 → resolved: Kubernetes-backed store ⇒ `remoteRef.key = adc-push-<cred-id>`,
  `property: value`, store `remoteNamespace = <console-ns>`; `Credential.source.remoteRef.key`
  for such a store should be `adc-push-<cred-id>` (or the adapter maps it). Not needed in the MVP.
* `07` goldens with ExternalSecrets: can be written with the shapes in `manifests/10`, `13`, `30`
  (prefix `adc/`).
* `07` IT-ESO-07 stays withdrawn; its former basis (b64enc once, mergePolicy Replace drops data
  keys) is recorded in Q4 if ever reinstated.

## Still open

* **Push-then-read ordering** on a value write to Vault (C08g): needs a design decision —
  e.g. ArgoCD sync waves (PushSecret before ExternalSecrets, relying on ArgoCD's health for
  PushSecret), a short ExternalSecret `refreshInterval`, or accepting up to 1 h staleness.
  Not decided by a spike (owner / design).
* Whether ArgoCD tracking labels/annotations copied from the ES onto the materialised Secret
  affect ArgoCD's view/pruning of that Secret (ArgoCD spike).
* PushSecret deletion edge cases (source Secret deleted first, removing a `data` entry): SP-24.
