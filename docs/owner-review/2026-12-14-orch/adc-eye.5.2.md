# adc-eye.5.2 — release 0.2 check: documentation

Provisional decisions of the second documentation pass of the 0.2 check (2026-12-17). Docs
only; no code, chart or test changed.

1. ACCEPTED: **AC-NEUT-02 settled by removal.** The open point of adc-eye.5 (E38 and E2 kept
   harness fields that AC-NEUT-02 forbids) is closed by adc-dqr.6.2 (PR #257), which removed
   them; the criterion is not narrowed. Checked: no name in `api/openapi.yaml`,
   `pkg/api/openapi.gen.go` or `web/src/api/schema.gen.ts` contains `harness`. Recorded in
   `docs/08` AC-NEUT-02. `docs/02` UI-7 already said "no harness field or display" (adc-dqr.6.1);
   it now also says the API does not report it.
2. OWNER (low priority): **`a2a` in AC-NEUT-02.** The criterion's list of forbidden names still
   contains `a2a` (from the runtime-neutral era), but the API has had `WorkerEndpoints.protocol:
   enum [a2a]` (E37) since the MVP, as designed in `docs/04` (`Capabilities.CallerProtocol`).
   A2A 1.0 is the public protocol callers use (FR-189), not a kagent object, so I recorded it
   as allowed like session and task. Other choice: drop the `protocol` field from E37 (the UI
   shows the request forms anyway); small API change, a bead in 0.3.
   ANSWERED 2026-12-17 (owner): the ban was a leftover of the runtime-neutral era; `a2a` and
   `contextId` removed from AC-NEUT-02's list, A2A names allowed in the API. E37 unchanged.
3. ACCEPTED: **FR-244 added to `docs/02`** for the pull-request path filter of adc-eye.1, which
   had an AC (AC-ENDPOINT-38), tests and install docs but no requirement in the spec; FR-172
   records the Bitbucket Cloud signature format (adc-eye.1 item 8). The text restates the
   accepted decisions of `adc-eye.1.md`; nothing new is decided.
4. ACCEPTED: **IT-WV-10 renumbered.** PR #259 added the Bitbucket signature test as a second
   `IT-WV-10`; it is now `IT-WV-11` (the code comment `IT-WV-10` in
   `pkg/inbound/webhook/hmac_test.go` names the older row and stays correct). The `docs/07`
   counts table now includes IT-PROXY-61 and IT-WV-11 (809 IDs, 436 active).
