# External Secrets Operator + Vault store (`adc-store`)

Bead adc-6qj.2; `00` §21.2, `06` §3.1 / §3.1.1, `07` §1.2 install variant **V**.

| What | Value |
|---|---|
| ESO | Helm chart `external-secrets` **2.15.0** (app v2.15.0, latest release at install time), namespace `external-secrets`, release `external-secrets`, 1 replica each of controller / webhook / cert-controller (`values.yaml`) |
| Served API versions | `ExternalSecret`, `SecretStore`, `ClusterSecretStore`: **`external-secrets.io/v1`** (v1beta1 present but not served). `PushSecret`, `ClusterPushSecret`: **`external-secrets.io/v1alpha1` only** (relevant to SP-15 / SP-24, `06` §3.1.1 V-1) |
| Store | `ClusterSecretStore adc-store` -> Vault `http://vault.vault.svc:8200`, KV v2 mount `adc` (`path: adc`, `version: v2`), capabilities `ReadWrite` (`cluster-secret-store.yaml`) |
| Vault auth | auth method `kubernetes` at `auth/kubernetes` (Vault's own SA token reviews tokens; `kubernetes_host=https://kubernetes.default.svc:443`); role **`eso`** bound to SA `external-secrets/external-secrets`, audience `vault`, policy `eso`, token TTL 1h / max 4h |
| Vault policy | `eso` = `vault-policy-eso.hcl`: create/read/update/delete/list on `adc/data/*` and `adc/metadata/*`; **not** `adc/delete/*` / `adc/destroy/*` (ESO's Vault provider does not use them: confirmed by the audit log, below) |
| Vault audit | file audit device `file/` -> `/vault/data/audit/vault-audit.log` on the vault-0 data PVC (JSON lines, values HMAC'd). Read: `kubectl --context kind-agent-dev-console-dev -n vault exec vault-0 -- cat /vault/data/audit/vault-audit.log \| jq ...`. ESO's requests carry `.auth.metadata.role=="eso"`, `.auth.metadata.service_account_name=="external-secrets"` (basis for `07` IT-ESO-08) |
| Anthropic key | `put-anthropic-key.sh` writes `~/.secrets/claude-api-key` to Vault `adc/platform/anthropic`, property `value` (file -> stdin -> vault-0, never printed). Consume with an ExternalSecret `remoteRef: {key: platform/anthropic, property: value}` against `adc-store` |

Scripts (all idempotent, `--context kind-agent-dev-console-dev` via `../../lib.sh`; Vault must be
unsealed — `../../vault-unseal.sh`):

* `install.sh` — ESO chart, Vault auth/policy/role/audit device, `adc-store`.
* `put-anthropic-key.sh` — optional, the live key for spikes.
* `smoke.sh` — PASS/FAIL checks; cleans up (`KEEP=1` keeps the test objects).

## Smoke results (2026-12-11)

```
PASS ClusterSecretStore adc-store Ready
PASS PushSecret API version served                       (v1alpha1)
PASS ExternalSecret pull-rel materialises adc/smoke/x    (remoteRef.key smoke/x)
PASS ExternalSecret pull-abs materialises adc/smoke/x    (remoteRef.key adc/smoke/x)
PASS PushSecret Ready
PASS PushSecret wrote adc/smoke/push-<rand>
INFO custom_metadata on the pushed entry: {"managed-by":"external-secrets"}
INFO finalizers on the PushSecret: ["pushsecret.externalsecrets.io/finalizer"]
PASS PushSecret delete removed adc/smoke/push-<rand> (metadata gone: all versions)
INFO Vault ops by role eso on the pushed key (audit log):
     read data x2, read metadata, create metadata, update data, delete data, delete metadata
PASS audit log has ESO (SA external-secrets) reads of adc/data/smoke/x
```

Findings for the spikes (preview only, SP-24 goes deeper):

* **Remote key form.** With `path: adc` on the store, `remoteRef.key` / `remoteKey` may be
  written relative (`credentials/<id>`) or with the mount prefix (`adc/credentials/<id>`, as in
  `06` §3.1.1): ESO strips a leading `adc/` — both resolve to `adc/data/credentials/<id>`.
  (Consequence: a real path `adc/adc/...` cannot be addressed with the prefix form.)
* **Push.** ESO first reads `metadata/` and `data/`, writes `custom_metadata managed-by=external-secrets`
  on `metadata/`, then writes `data/`. It refuses to overwrite an entry without that marker
  (ESO's documented behaviour; not exercised here).
* **Delete (`deletionPolicy: Delete`).** The PushSecret carries finalizer
  `pushsecret.externalsecrets.io/finalizer`; on deletion ESO issues `DELETE adc/data/<key>`
  (KV v2 soft delete of the latest version) **and** `DELETE adc/metadata/<key>` (removes all
  versions and the metadata), so nothing is left in Vault — not a soft delete. In this test the
  source Secret still existed; the "Secret already gone" order is SP-24's.

## Using `adc-store` in a spike

```yaml
apiVersion: external-secrets.io/v1
kind: ExternalSecret
metadata: {name: anthropic, namespace: <ns>}
spec:
  secretStoreRef: {kind: ClusterSecretStore, name: adc-store}
  target: {name: anthropic}
  data:
  - secretKey: value
    remoteRef: {key: platform/anthropic, property: value}
```
