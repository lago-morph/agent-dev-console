# SP-07 proxy part: does the Inbound Auth Proxy use a changed Secret value without a restart?

Bead adc-6qj.29 · `06` GAP-20 · `09` §B SP-07 (B-10) · `07` §6 row SP-07 · date 2026-12-14 (UTC) ·
cluster `agent-dev-console-dev` · re-run: `./run.sh` (cleanup: `./run.sh cleanup`). The kagent and
agentgateway parts are in `../RESULTS.md` (bead adc-6qj.8).

**Result: PASS. Yes, without restart, within about 0.1–0.5 s.** The proxy watches the Secrets of
its namespace (informer, `pkg/inbound/source.go`); a changed value of the Endpoint's credential
Secret is used from the next request on; the old value is rejected (`401`) from the same moment.
No restart, nothing else to do.

## Setup

* Dev proxy deployment of bead adc-aek (`charts/adc-inbound-proxy/dev`): Endpoint `ep-bearer`
  (bearer-token) with credential Secret `adc-system/adc-cred-ep-bearer-token`, key `value`
  (`06` §6.5 routing-table reference); the proxy instance `adc-inbound`, 1 replica.
* Client: the wave-2 caller pod (`../../wave2/env.sh`); target `POST
  http://adc-internal…/ep-bearer/recorder-stub` (agent-recorder answers at once, so the probe
  measures the proxy).
* A rotation: a new random value is written with `kubectl create secret … --dry-run=client -o
  yaml | kubectl apply -f -` (the Secret update ESO makes after a `force-sync`, SP-07 Q3, is the
  same API update). A probe loop in the caller pod sends, every ~100 ms, one request with the old
  and one with the new value and prints the epoch ms and both statuses (`out/R*-probes.txt`).
  Times below are from the **start** of `kubectl apply` (the apply itself took 344–461 ms).
* Values are random per run, kept in a mode-700 temp dir and in the caller pod's `/tmp`, never
  printed. The last rotated value stays in the Secret (`smoke.sh` reads the Secret).

## Facts (`out/run-output.txt`)

| Case | Before the change | New value first accepted | Old value last accepted | After the switch |
|---|---|---|---|---|
| R1 | old 200, new 401 (23 probes) | +372 ms | +216 ms | consistent: old 401, new 200 |
| R2 | same | +472 ms | +472 ms (same probe round) | consistent |
| R3 | same | +500 ms | +315 ms | consistent |

* No mixed results after the switch (no request accepted with the old value once the new one
  worked), and no window in which neither value was accepted. There is **no overlap** (the old
  value stops at once): matches the withdrawal of rotation overlap (`09` A-15).
* Proxy Pod `adc-inbound-86675776db-wfc9t` `restartCount` 0 before, after R1–R3 and at the end;
  same Pod throughout.
* D1 — Secret **deleted**: every request to `ep-bearer` (right or wrong token) → `503`, proxy log
  `outcome=unavailable reason=secret_unavailable` (`04` §4.2 A-06 behaviour). Secret re-created
  with the same value: `200` again within 2 s, no restart.

## Can now be written

* `06` GAP-20: resolved for the proxy too (all three consumers).
* `07` `Tc_rotate` for the proxy: observed ≤ 0.5 s from the Secret write (bound e.g. 5 s);
  IT-PROXY-41 (without overlap; the "(a) with overlap 60 s" variant is stale, A-15),
  IT-CTRL-17, IT-PROXY-11 (value part): old value `401`, new value accepted within `Tc_rotate`,
  proxy restartCount 0. Value-Secret deleted → `503` for that Endpoint only (IT-PROXY-11 style).
