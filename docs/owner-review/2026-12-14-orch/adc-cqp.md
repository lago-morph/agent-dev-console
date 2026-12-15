# adc-cqp (ACC: acceptance): provisional decisions and owner items

Beads adc-cqp.1-.7. Report: `docs/install/acceptance-report.md`.

1. ACCEPTED: **AC-CRED-22 status code.** The AC says an inline Credential in a create is
   rejected with 400; the console answers 422 `validation` with a field error (`json: unknown
   field "credential"`), as `api/openapi.yaml` and `docs/04` §4.3 define for every validation
   error. Chose: the check accepts 400 or 422 with a field error, plus no commit and no
   Credential. Otherwise: the API would map unknown members to 400 (C5, one handler); the check
   then needs no change.
2. ACCEPTED: **AC-NEUT-01 range.** "The GitOps repo after the full suite" is read as every
   commit since the fresh install (the last `install-s1.sh` commit that emptied `console/`);
   older history belongs to earlier installs. Commits of the console's `init` and `regenerate`
   change only `generated/` by design (`docs/04` §9.5 steps 3, 5) and are allowed; shared
   adapter objects without owner labels (the routing table `adc-inbound-routes`) may change
   with any console commit. Otherwise: `ACC_NEUT_SINCE` sets another start; no rework.
3. ACCEPTED: **UI-only parts as component tests.** AC-MODEL-13, the Generate button of
   AC-CRED-21 and the field choices of AC-CRED-22 are evidenced by the C6 Vitest tests (IT-UI-19,
   -10, -31, -30) plus the API parts in `test/acceptance`, not added to the owner's manual list
   (to keep it at the five items of the R3 checklist). Otherwise: two more items in the manual
   session.
4. ACCEPTED: **AC-ENDPOINT-35 push config.** kagent refuses an `http://` push URL, so the check
   sends an `https://` one and checks that the call is accepted; the callback itself is the
   MVP-should clause and is not checked.
5. ACCEPTED: **AC-ENDPOINT-37 real delivery** is GitHub's `ping` event, sent when the hook is
   created, to the external URL of the S3 webhook Endpoint (through Cloudflare and the tunnel);
   the hook is deleted afterwards.

## Needs owner

* The manual session (`docs/install/acceptance-owner-checklist.md` §2), with the agent for the
  non-admin item.
* Tokens T1-T4 (checklist §1) for the first Connections (bead adc-cqp.6) and the read-only half
  of AC-GITREPO-15; none was present on 2026-12-15. Without them: waive.
* Accept the report or waive its OWNER items and the left-out slice parts (bead adc-cqp.7).
