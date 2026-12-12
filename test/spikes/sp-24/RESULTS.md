# SP-24 results: ESO PushSecret -> Vault KV v2 (bead adc-6qj.19)

Date: 2026-12-12 (UTC). Aliases: GAP-29, V-1, V-23; R-15.
Full run: `./run.sh` (14 cases, 646 s, 0 FAIL), raw output in `run-output.txt`.
Ad-hoc probe for the update trigger (annotation / label / Secret annotation) is folded into case c02.

## Versions / environment

```
$ kubectl --context kind-agent-dev-console-dev -n external-secrets get deploy -o custom-columns=N:.metadata.name,I:.spec.template.spec.containers[0].image
external-secrets                   ghcr.io/external-secrets/external-secrets:v2.15.0   (--concurrent=1)
external-secrets-cert-controller   ghcr.io/external-secrets/external-secrets:v2.15.0
external-secrets-webhook           ghcr.io/external-secrets/external-secrets:v2.15.0
vault-0: hashicorp/vault:2.2.2; Kubernetes v1.37.0
PushSecret CRD: served external-secrets.io/v1alpha1 only; spec keys data, dataTo, deletionPolicy (Delete|None, default None),
  refreshInterval (default 1h0m0s), secretStoreRefs, selector, template, updatePolicy (Replace|IfNotExists, default Replace)
  status keys conditions, refreshTime, syncedPushSecrets, syncedResourceVersion
Vault mount adc config: {"cas_required":false,"delete_version_after":"0s","max_versions":0}  (0 = Vault default, 10 versions kept)
```

Store `adc-store` (shared, unchanged). For the failure cases the spike used its own
`ClusterSecretStore sp24-flaky` (same Vault, same `eso` role) whose server is Service
`spike-sp24/sp24-vault` (ExternalName -> vault.vault.svc); "Vault unreachable" = repoint that
Service to `sp24-nowhere.invalid`. Manifests in `manifests/`; the PushSecret is the exact
`06` §3.1.1 shape (`manifests/20-pushsecret-generated-shape.yaml`, rendered by `ps()` in run.sh),
remote key written with the `adc/` prefix (`adc/spikes/sp24/<case>`), stored at
`adc/data/spikes/sp24/<case>` (prefix stripped, as reported by the ESO install).
"ESO ops" below = Vault audit-log requests with `.auth.metadata.role=="eso"` on that path.

## Questions -> observed facts

### 1. Create (c01) — PASS
Generated shape is accepted as is (V-1: `external-secrets.io/v1alpha1` is right for ESO 2.15).
Value in Vault and `Ready=True` ~2 s after `kubectl apply`; KV `current_version` 1; the entry has
only property `value`; ESO sets `custom_metadata {"managed-by":"external-secrets"}`; finalizer
`pushsecret.externalsecrets.io/finalizer`.
```
c01 Vault adc/spikes/sp24/c01 property value written (2.1s after apply) / Ready=True 2.2s
vault: {"cur":1,"cm":{"managed-by":"external-secrets"},"v":{"1":"live"}}
ESO ops: create adc/metadata x1; read adc/data x1; update adc/data x1
```

### 2. Update of the value (c02) — the key finding
**ESO 2.15 does not watch the source Secret.** Changing the value (and a label) of Secret
`c01` was not pushed for 45 s (with the default `refreshInterval` 1h it is pushed at the next
refresh, i.e. up to 1 h later); `status.syncedResourceVersion` did not change and ESO made no
Vault request. A change to the **PushSecret's own metadata** (annotation or label) triggers an
immediate reconcile: pushed 0.3 s later. `syncedResourceVersion` = `<generation>-<hash of the
PushSecret's labels+annotations>`. Annotating the Secret does nothing.
```
c02 Secret change (value + Secret label) NOT pushed within 45s ... syncedResourceVersion unchanged=yes; ESO ops: (none)
PASS c02 annotation change on the PushSecret pushes the new value (0.3s)
vault: {"cur":2,...,"v":{"1":"live","2":"live"}}     version 1 still readable (kv get -version=1)
ESO ops: read data, read metadata, update data, update metadata
c02 re-push with unchanged value: version 2; ESO ops: read adc/data x1; read adc/metadata x1
```
Each changed push = a new KV v2 version (older versions stay readable, up to the mount's 10).
An unchanged value is never re-written (c03: 6 refreshes in 30 s at `refreshInterval: 5s` -> only
reads, `current_version` stays 1).

### 3. Status (all cases)
Only one condition type, `Ready`. Observed reasons/messages:

| Situation | Ready | reason | message |
|---|---|---|---|
| pushed | True | Synced | `PushSecret synced successfully` |
| `updatePolicy: IfNotExists`, entry exists | True | Synced | `PushSecret synced successfully. Existing secrets in providers unchanged.` |
| Vault unreachable / entry not ESO-managed | False | Errored | `set secret failed` |
| source Secret missing at reconcile (PushSecret created first) | False | Errored | `could not get source secret` |
| source Secret deleted after a successful push, then a reconcile | False | SourceDeleted | `source secret deleted; provider secrets cleaned up` |
| delete while Vault unreachable | False | Errored | `failed to delete secrets from provider` |

Messages are generic; the cause is only in the ESO controller log (e.g. `secret not managed by
external-secrets`, `dial tcp: lookup ... no such host`). Events mirror the condition (`Normal
Synced`, `Warning Errored`, `Normal SourceDeleted`). `status.syncedPushSecrets` =
`{"ClusterSecretStore/<store>": {"<remoteKey>/<property>": {match, conversionStrategy}}}`, plus
`refreshTime`; it does not carry the Vault version, and it stays populated while Errored.
`Ready` reflects the last reconcile only: with the default 1h refresh a stale value after a
Secret change still shows `Ready=True` (c02, c04).

### 4. Delete the PushSecret, `deletionPolicy: Delete` (c06, c08, c09) — PASS
Entry fully removed (no metadata, all versions gone — not a KV v2 soft delete), < 1 s:
```
c06 PushSecret gone 0.3s after delete; Vault entry fully deleted (metadata + all versions)
ESO ops: read adc/data, read adc/metadata, delete adc/data x1, delete adc/metadata x1
```
Same result in every order the console/ArgoCD can produce:
* Secret deleted first, PushSecret 20 s later, no reconcile in between (default 1h refresh):
  PushSecret stayed `Ready=True`, then its deletion removed the entry (c08, PASS).
* Secret deleted first, then a reconcile happens before the PushSecret is deleted (c08r, 5 s
  refresh): ESO **itself deletes the Vault entry** (data + metadata) at that reconcile and sets
  `Ready=False reason=SourceDeleted`; deleting the PushSecret afterwards finishes at once (PASS).
* Secret and PushSecret deleted in one request, both orders (c09a/b): entries removed (PASS).

`deletionPolicy: None` (c11): no finalizer is added; the entry stays after the delete.

### 5. Recreate with the same key (c07)
New PushSecret on the deleted path writes a fresh entry: `current_version` 1, old history gone.

### 6. Secret deleted while its PushSecret stays (c08r) — undocumented, sticky
After `SourceDeleted`, re-creating the Secret is **not** pushed by later refreshes (30 s at 5 s
refresh); only a change to the PushSecret's metadata re-pushes it (0.4 s). With the default 1h
refresh the cleanup itself happens at the next refresh (or PushSecret change). So an accidental
delete of `adc-push-<cred-id>` deletes the Vault entry (and with it what `adc-cred-*`
ExternalSecrets read) within the refresh interval.

### 7. Removing one `spec.data` entry (c10) — observed only
ESO cleans up the removed entries: a removed property on a path that keeps other properties ->
path rewritten without it (new version); a removed entry that was the only one on its path ->
the whole path deleted (data + metadata).
```
before: c10a {"other":..,"value":..}  c10b {"value":..}
after removing 2 of 3 entries: c10a data={"value":..} cur 3; c10b absent(no metadata)
ESO ops c10b: read data, read metadata, delete data, delete metadata
```

### 8. Drift: value changed in Vault out of band (c04)
With a refresh interval, ESO restores the value at the next refresh (5 s interval: 4.4 s; it
writes a new version). Out-of-band soft delete of the latest version -> re-pushed as a new
version; out-of-band metadata delete -> re-created at version 1. With the default 1h the
out-of-band value stays (>= 40 s observed) and `Ready` stays True. A property added out of band
survives a later push (ESO merges property `value` into the entry; it does not enforce "only
`value`").

### 9. Pre-existing entry not written by ESO (c05) and `updatePolicy` (c05b/c)
* `Replace` onto an entry without the `managed-by` marker: not overwritten; `Ready=False
  Errored "set secret failed"` (log: `secret not managed by external-secrets`); deleting the
  PushSecret leaves that entry untouched.
* `IfNotExists`: creates a missing entry, but never updates an existing one (also its own, after a
  value change + PushSecret change) and reports `Ready=True` with "Existing secrets in providers
  unchanged." -> unusable for console value changes; keep `Replace`.

### 10. Two PushSecrets on the same path/property (c12) — observed only
Both `Ready=True`, no conflict detected; the value flips on every refresh and each flip is a new
version (16 versions in 40 s at 5 s refresh; only the last 10 kept). Deleting one PushSecret
deletes the **whole** entry; the other re-creates it (version 1) at its next refresh.

### 11. Vault unreachable (c13, store sp24-flaky) and PushSecret before its Secret (c14)
* Secret change with Vault cut (10 s refresh): `Ready=False Errored "set secret failed"` 13 s
  later; Vault keeps the old value. The store itself still showed `Ready=True` at that moment.
* PushSecret created while cut: `Ready=False Errored`. ESO retries errors with controller
  back-off (independent of the 1h refresh): pushed 15-63 s after Vault came back (back-off grows
  with the outage length).
* Deleting the PushSecret while cut: it **stays** (deletionTimestamp set, finalizer kept,
  `Ready=False "failed to delete secrets from provider"`); after Vault is back ESO completes the
  delete by itself (14-61 s later) and the entry is gone — no orphan, no manual step.
* PushSecret before its Secret (c14): `Ready=False Errored "could not get source secret"`,
  retried; pushed ~5 s after the Secret appeared.

## Conclusion

The generated shape (`06` §3.1.1: v1alpha1, one PushSecret and one path per Credential,
property `value`, `deletionPolicy: Delete`, `updatePolicy: Replace`) works against Vault through
ESO only. Create works in ~2 s; deletion of the PushSecret removes the whole KV v2 entry (all
versions, metadata) in every deletion order the console/ArgoCD can produce, and is retried until
Vault is reachable. **But a value change in Secret `adc-push-<cred-id>` alone is not pushed until
the next `refreshInterval` (default 1 h)**: `04` §5.9 / `06` §3.1.1 "Write" as written would leave
the old value in Vault for up to an hour.

## Can now be written

* `06` §3.1.1 / V-1: `apiVersion: external-secrets.io/v1alpha1` confirmed (drop VERIFY); field
  names as in the shape; status = condition `Ready` with the reasons in §3 above.
* `06` §3.1.1 "Write" and `04` §5.9 / §3.5 (C5): a new value needs a PushSecret change to be
  pushed promptly. Facts for the owner's choice (see "Owner must decide"): a changed PushSecret
  annotation pushes in < 1 s after ArgoCD applies it; a short `refreshInterval` pushes within the
  interval at the cost of 2 Vault reads per PushSecret per interval (no writes when unchanged)
  and also repairs drift.
* `02` FR-045 / FR-240, `05` DM-INV-24, `06` §3.1.1 "Delete", R-15: deleting the PushSecret with
  `deletionPolicy: Delete` removes the Vault entry entirely (DELETE `adc/data/<key>` +
  DELETE `adc/metadata/<key>`, all versions); the order of Secret deletion and PushSecret prune
  does not matter; if Vault is down the PushSecret stays (finalizer) and the delete completes
  when Vault returns. The `eso` policy needs no `adc/delete|destroy` capability.
* `07` IT-SW-04 (remote): manifest part as written (no change needed by SP-24) — plus whatever
  update trigger the owner picks (e.g. the write-value commit changes the PushSecret annotation).
* `07` IT-SW-06 / IT-API-14: readiness = `status.conditions[type=Ready]`; success `True/Synced`
  within ~2 s of apply; failure `False/Errored` (generic message) — a "never Ready" case is
  `Errored`; a store outage recovers by back-off without console action.
* `07` IT-SW-13 / IT-ESO-08 (remote): after the delete commit is synced, `vault kv metadata get
  adc/credentials/<id>` returns nothing and the audit log shows role `eso` DELETE on
  `adc/data/credentials/<id>` and `adc/metadata/credentials/<id>`; also when the Secret was
  deleted first.
* `07` IT-ESO-02: each Credential's value at its own path, property `value` only, version 1,
  `custom_metadata managed-by=external-secrets`; a value change creates the next version (once
  pushed) and leaves the previous one readable.
* `07` IT-FI-09: Vault unreachable -> `Ready=False reason=Errored message="set secret failed"`,
  Vault value unchanged, auto-recovery after restore; deleting meanwhile leaves the PushSecret
  terminating until Vault is back.

## Still open / not tested

* Vault permission denied (needs a Vault policy change; not done), ClusterSecretStore deleted
  before the PushSecret, ESO controller down during a prune, finalizer removed by hand (would
  orphan the entry — not tested), real ArgoCD prune (simulated with kubectl deletes; ArgoCD's
  foreground propagation not exercised).
* The generic status message: a console that wants the cause has to read ESO logs/events
  (events also only say "set secret failed").

## Owner must decide

1. How a value change reaches Vault: (a) the `write-value` commit also changes the PushSecret
   manifest (e.g. annotation carrying `valueVersion`), (b) a short `refreshInterval` on every
   generated PushSecret, or (c) both. Today's text (manifest only in the create commit, ESO
   default refresh) gives up to 1 h of stale value. (a) also clears a sticky `SourceDeleted`.
2. Whether drift repair is wanted (only with a finite, short `refreshInterval`).
3. Accepting that deleting `adc-push-<cred-id>` alone (by anyone) deletes the Vault entry at the
   next reconcile and leaves the PushSecret in `SourceDeleted` until its manifest changes.
4. Uniqueness of paths is on the console: ESO does not detect two PushSecrets on one path and a
   delete of either removes the shared entry.
