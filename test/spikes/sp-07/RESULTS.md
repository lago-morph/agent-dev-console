# SP-07 results: is a changed Secret value used without a restart? (kagent and agentgateway parts)

Bead adc-6qj.8 · `06` GAP-20 · `09` §B SP-07 (B-10) · `07` §6 row SP-07 · date 2026-12-12 (UTC)

The Inbound Auth Proxy part is a separate bead (adc-6qj.29): [`proxy/RESULTS.md`](proxy/RESULTS.md)
(2026-12-14: yes, without restart, within about 0.5 s).

## Setup

* Cluster `agent-dev-console-dev`. Everything this spike creates is prefixed `sp07-`: namespace
  `spike-sp07`, plus `sp07-*` objects in `adc-runtime`. The shared WorkerPool and Harness are used
  but not changed.
* **Runtime Agent** `sp07-a` (`manifests/01-kagent.yaml`):
  * ModelConfig `sp07-stub` points at stub-llm, with `apiKeySecret: sp07-model-key` and
    `apiKeySecretKey: value`.
  * EgressPolicy `sp07-a-egress` has the 06 §4 shape (header `X-ADC-Gateway-Token`, `prefix: ""`,
    `secretKeyRef sp07-a-gw-token/token`). Its origin is the spike's own Gateway.
* **Own egress Gateway** `sp07-egress` in `spike-sp07` (`manifests/00-gateway.yaml`, ClusterIP):
  * route `sp07-full-echo` has the 06 §2.4 shape: `apiKeyAuthentication` from Secret
    `sp07-gwkeys` (one key per agent), then the header is stripped, then echo-origin.
  * route `sp07-raw-echo` is for diagnosis only: no check and no strip, so echo-origin records
    the token that was injected.
* **One probe** is one A2A `SendMessage` with stub directive `#script:sh` (the agent runs `wget`
  against both routes). The probe reads three things:
  * the `x-api-key` sha256 that stub-llm recorded (the model key),
  * the `X-ADC-Gateway-Token` that echo-origin received on the raw route,
  * the HTTP status of the full route.
* Values are random per run. They are never printed: `run.sh` maps them to labels
  `v1..v3` (model key) and `t1..t3` (gateway token).
* **Phase A** changes plain Secrets with `kubectl apply`.
* **Phase B/C/D** use ExternalSecrets from Vault `adc/spikes/sp07/*` (`manifests/10-eso.yaml`,
  06 §2.4 / §9.1 shapes). A rotation is a Vault write followed by a `force-sync` bump, as in
  SP-15.
* **Outputs:** `run.sh` sets up, runs all cases and prints PASS / FAIL / OBSERVED (`run.sh cleanup`
  deletes everything). The recorded run is `out/run-output.txt` (run 6c7332). An earlier,
  interrupted run is `out/run2-partial.txt` and gave the same numbers. The provider log extract is
  `out/credential-resolutions.tsv`.

## Versions

```
kagent-controller        ghcr.io/kagent-dev/kagent/controller:1.1.0-beta1
Substrate (ate-system)   ateapi/atecontroller/ate-idp-server v1.1.0-rc.1;
                         k8s-credential-provider ghcr.io/kagent-dev/substrate/kubernetes-secrets:v1.1.0-rc.1;
                         atenet-egress / atenet-router cr.agentgateway.dev/agentgateway:v1.7.0
agentgateway             controller cr.agentgateway.dev/controller:v1.8.1; sp07-egress proxy agentgateway:v1.8.1
ESO                      ghcr.io/external-secrets/external-secrets:v2.15.0
```

## How the credential path works (needed to read the facts)

* **No Secret is mounted into the agent runtime and none is put in its env.**
  * The ModelConfig key and the EgressPolicy token are injected by the Substrate egress gateway
    (`atenet-egress`, agentgateway 1.7.0). It replaces the placeholder `kagent-credential-injected`
    on the way out.
  * The egress gateway gets the value from `k8s-credential-provider`, which reads the Secret.
  * Case **E**: the runtime env has `ANTHROPIC_API_KEY=kagent-credential-injected`. No key or
    token value appears in the env or in files under `/run`, `/var/run/secrets` or `/etc`. (SP-02
    found the same for the gateway token.)
* **There is no agent pod to roll.**
  * An A2A context is a Substrate actor session (the `contextId` is the actor
    `session-<uuid>`).
  * Actors run in the shared WorkerPool pod `kagent-default`.
* **Credentials are resolved once per actor session and then cached for about 5 minutes.**
  * The provider logs `resolving credential` once per session and Secret. It does not log one per
    request (`out/credential-resolutions.tsv`).
  * This matches kagent's own docs (`docs/architecture/credential-injection.md`): "Rotation is
    handled by the gateway; its credential cache can take up to five minutes to refresh, without
    recompiling or restarting an agent."

## Questions → facts

### Q1 Is a changed ModelConfig `apiKeySecret` value used without a restart? Yes, but with caching.

* **New contexts use the new key within seconds.**
  * Plain Secret change (A1): the new key was first seen on a probe sent 9.5 s after the change;
    the probes sent at 1.9 s, 3.5 s and 6.5 s still had v1. In the earlier run it was seen 8.3 s
    after the change.
  * Through ESO (B1, C): see Q3.
* **Contexts that existed before the change keep the old key until their session's cache
  refreshes, which takes up to about 5 minutes.**
  ```
  A1  probe 7  t= 11.0s ctx=…590615 (pre-change context) model-key=v1x2
  D   pre-rotation context ctx=…1e354d, probed every 60 s:
      t=1.8/63.5/128.3/192.1s model-key=v1x2 gw-token=t1 full-route=401
      t=255.4s                model-key=v3x2 gw-token=t3 full-route=200
  provider log: session …230f321e354d resolved 04:52:00.6, next 04:57:25.8 (=325 s; probed at
                that moment, i.e. refreshed lazily on the first request after ~300 s), nothing in between
  ```
  The refresh time is counted from the session's last resolution, not from the Secret change.
  Requests in between do not extend the cache.
* **kagent does not react to the value at all.**
  * `ModelConfig.status.secretHash` changes (`4b132f65290b → fcdbdc24d168`).
  * Agent `generation`, `desiredRevision`, `latestSuccessfulRevision` and the `Ready` transition
    time all stay the same.
  * The `kagent-default` pod has 0 restarts and the same start time (A1r, A1p, B1p).
  * Secret values do not affect revision identity (kagent docs, quoted above).

### Q2 Is a changed EgressPolicy-injected gateway token (`<a>-gw-token`) used without a restart? Yes, with the same caching.

* **With overlap (A2).** The gateway accepted {t1, t2}, then `sp07-a-gw-token` was changed to t2.
  A new context injected t2 on its first probe (3.8 s; 7.6 s in the earlier run) and the full
  route answered 200. The pre-change context kept injecting t1 (probe at 5.7 s).
* **Without overlap (A3).** This is the 06 §2.4 shape with one key per agent: `sp07-gwkeys` and
  `sp07-a-gw-token` were both changed to t3 at once.
  * New contexts got **401 for about 5–8 s**: the Substrate egress still injected t2 while
    agentgateway already accepted only t3.
  * Then t3 and 200.
  * The agentgateway side picks up the change within about 1 s, as already known from SP-01,
    SP-19 and SP-39, so the window comes from the Substrate cache.
* **Existing contexts with the old token get 401 until their session cache refreshes** (up to
  ~5 min). B1 and D show this: `full-route=401` on the pre-rotation context for 192 s and more.

### Q3 End to end through ESO (Vault write + `force-sync` bump)

```
B1  Secrets updated by ESO: sp07-model-key@0.56s sp07-a-gw-token@0.66s sp07-gwkeys@0.75s (after the bump)
    new contexts: t=2.7s v1/t1 401 · 5.4s v1/t1 401 · 8.1s v1/t1 401 · 10.9s v2/t2 200
    pre-rotation context at 12.6s: v1/t1 401
C   Secrets updated at 0.71/0.87/0.99s; a new context every 1 s:
    c1..c6 (sent 1.0–6.0 s) v2/t2 (old), c7..c25 (sent 7.0–25.2 s) v3/t3 (new)
    earlier run: c1..c7 (0.9–7.0 s) old, c8..c25 (8.0–25.1 s) new
B2  Vault write without bump: still the old value 20 s later (ESO default refreshInterval 1h; SP-15)
```

* ESO updates the Secrets within 1 s of the bump (as in SP-15).
* **New contexts use the new value about 6–10 s after the bump.** Both values switch together. The
  same new-session lag is seen with plain Secrets, so it is in the Substrate credential path
  (provider and egress), not in ESO.
* **Already running contexts use the new value only after up to ~5 min** (D).
* Nothing restarts and no kagent object changes.

### Q4 agentgateway (`backend.auth`, `apiKeyAuthentication`): already known, not repeated

* Changed Secrets referenced by `apiKeyAuthentication` and `backend.auth` are reloaded live in
  about 0.3–1 s, without a restart (SP-01, SP-19, SP-39).
* Here that was confirmed only as a side effect: after the `sp07-gwkeys` change, the first new
  context carrying the new token got 200 (A2, A3, B1, C). The `sp07-egress` pod was not restarted.

## Conclusion

1. **FR-044: nothing has to be done after a value write except the `force-sync` bump.**
   * No Agent annotation bump, no restart, no re-apply.
   * kagent (through Substrate) and agentgateway both pick up a changed Secret value on their own.
2. **Delay.** All figures are from the dev cluster, with n of about 6 rotations.

   | Who uses the new value | When |
   |---|---|
   | ESO Secret | under 1 s after the bump |
   | agentgateway (`apiKeyAuthentication`, `backend.auth`) | about 1 s |
   | kagent, new contexts | about 4–10 s |
   | kagent, contexts that already exist | up to about 5 min (per-session credential cache in the Substrate egress gateway; kagent documents "up to five minutes") |

3. **Consequences of the 5-minute cache.**
   * **Gateway tokens.** Changing a gateway token without overlap (06 §2.4 has one key per agent)
     causes 401s on the Connection:
     * for about 5–10 s on new contexts,
     * for up to about 5 min on running contexts.
   * **Model keys.** The old model key goes on being sent by running contexts for up to about
     5 min. So if a provider key is revoked right after rotation, running conversations fail for
     up to about 5 min. They do not fail if the old key stays valid for at least 5 min (an
     overlap).

## Can now be written

* **04 FR-044 / UC-14 step 3, 06 GAP-20 (resolve), 04 R-09 (re-state).**
  * Consumers pick up a changed Credential value without a restart. Only the ESO `force-sync`
    bump is needed.
  * Propagation:
    * ESO: under 1 s.
    * agentgateway: about 1 s.
    * kagent: new A2A contexts within about 10 s; existing contexts within about 5 min
      (Substrate per-session credential cache).
  * R-09 changes from "not picked up without restart" to "stale for up to about 5 min in running
    contexts".
* **07 IT-EGW-10 and IT-ESO-05** (rotate `echo-a-token`, a Connection credential through
  agentgateway `backend.auth`).
  * Expected result: after the rotation and bump, the origin receives the new value within the
    agentgateway reload bound. Using `Tc_rotate` of about 10 s is safe.
  * No pod restarts (restartCount unchanged).
  * This is agentgateway-only, so the kagent 5-min cache does not apply.
* **07 `Tc_rotate` (§ line 389).**
  * agentgateway-side consumers: about 1 s after the Secret update.
  * kagent-injected consumers: 10 s for a new context. A test must use a new context, or allow
    up to 300 s (plus a margin, for example 330 s) for a running context.
* **Gateway-token rotation** (if it is ever brought back; it is withdrawn in 06 §2.4 item 5). A
  safe rotation needs overlap:
  1. add the new key to `adc-gwkeys-<c>` next to the old one,
  2. change `<a>-gw-token`,
  3. remove the old key after more than 5 min.
* **AC-CRED-07, -08 and AC-PERM-24 (value part)** can state the delays above.

## Still open

* **IT-PROXY-41, IT-CTRL-17 and IT-PROXY-11 (value part).** These are the Inbound Auth Proxy
  part, adc-6qj.29.
* **The exact upper bound of the new-session lag** (observed 3.8–9.5 s). Where it comes from is
  not identified: provider Secret cache or egress cache. The Substrate source was not read.
* **Whether the 5-minute session cache is configurable** in Substrate v1.1.0-rc.1. No setting was
  found in `atenet-egress-agentgateway-config`.
* **Real Anthropic was not used.** The ModelConfig key path is the same egress injection whatever
  the provider is.
* **For the owner:** is a stale window of up to 5 min for running conversations acceptable after
  a model-key or gateway-token rotation? If not, the options are: keep the old key valid for at
  least 5 min, or (for gateway tokens) rotate with overlap. A spike does not design a fallback;
  this is a decision for the docs.
