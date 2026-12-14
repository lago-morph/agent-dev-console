# adc-w0t: G1 replan (2026-12-14) — for owner review

Bead adc-w0t reviews the MVP plan as a whole against the wave-1 spike results (G1 topic beads
adc-1g1 egress, adc-ca2 secrets, adc-7ri inbound, adc-az3 runtime and identity). The owner was
away. The orchestrator's instruction was to apply cheap, reversible changes provisionally and to
log them here. Anything that would drop MVP scope is only proposed (section D). The same report
is a comment on adc-w0t.

## A. What the spikes changed (summary; details are in the four G1 beads and docs 04/06/07/09/10)

- **Egress (C14):** per-agent isolation works as designed (SP-01, SP-02); no redesign needed.
  Route shape changes: one route rule per method (SP-39). Basic auth is feasible through a backend
  transformation. `in: query` can be expressed (SP-19). Always write `secretRef.key: value`.
  Nothing is generated for inference (SP-03).
- **Secrets (C12):** the ESO shapes are settled on 2.15. The delete path works as designed.
  New finding: a changed value does not reach Vault until the PushSecret manifest changes
  (09 A-59). The order of the Vault push and the consumers' re-read is also open (A-60).
- **Inbound (C15, C7):** the webhook wrap runs in agentgateway. Each rule allows one
  transformation only, and the webhook policy sets `:path` itself. No ReferenceGrants are needed.
  No external-dns annotations go on routes: hostnames are enough. The identity header is
  `Authorization: Bearer <JWT>`; kagent does not check the signature. Cloudflare cuts sync calls
  and silent SSE streams at about 125 s.
- **Runtime and identity (C13, C3):** a Prompt edit needs only the ConfigMap write, and it
  reaches new conversations. The shipped Anthropic fields exist in the CRD. Deleting an Agent
  leaves its conversations alone. No IdP sends a group claim, so the admin role comes from a
  whitelist of subjects in a ConfigMap (00 §23; details open as A-70).
- **Harness (C8, SP-21):** the image works. Only `/data/workspace` survives a turn, so the
  proposed `cloneRoot` default `/tmp/repos` re-clones on every turn. Agents have no git commit
  identity.

## B. Checks

| Check | Result |
|---|---|
| Platform pins (C11) vs. what the spikes ran against | **Match.** `platform/versions.yaml` (Kubernetes v1.37.0, agentgateway v1.8.1, kagent v1.1.0-beta1, Substrate v1.1.0-rc.1 with `atenet-*` on agentgateway v1.7.0, ESO 2.15.0, Vault 2.2.2, Gateway API v1.7.0, external-dns 0.24.0) matches the versions named in `test/spikes/*/RESULTS.md`. Read-only `helm list -A` on the host clusters `agent-dev-console-dev` and `agent-dev-console-mvp` shows the same chart versions. The two external-dns owner ids are distinct (`adc-dev-*` on dev). |
| Wave 2 (SP-11, SP-23, SP-31, SP-07 proxy part) | **Not stuck, but on the critical path.** SP-21 is done. The other four wait on adc-aek (first runnable proxy in the dev cluster), which waits on adc-8yj (Decompose C7), which waits on F0 (adc-xq7: R0 adc-mee is in progress, adc-0qg/adc-4jv wait on the PR gate). G2 (adc-knf) gates S3 and S4. |
| C12-C15, S1-S3 scope and dependencies | See section C. No epic is now unnecessary. No new epic is needed. |

## C. Provisional decisions applied (cheap to reverse)

Each item gives: the question, the options, the choice, the reason, what changes if the owner
picks another option, and the cost of rework.

1. **S1 no longer waits for the whole C10 epic.**
   - Question: S1 (adc-cy3) depended on the C10 epic (adc-tiy). C10's open child adc-tiy.5
     (stub-llm `#script:git`) waits on owner answers and only matters for S2 (AC-GITREPO-15).
   - Choice: S1 depends on adc-tiy.6 (stubs on the host) instead of the epic. S2 (adc-2zg) now
     depends on the C10 epic.
   - Why: otherwise owner questions about git stubs hold up the console-to-git slice.
   - If the owner disagrees: restore the old dependency with one `bd dep add`. No rework.
2. **Wave-2 critical path raised to P1.**
   - Change: adc-8yj (Decompose C7) was P2 and is now P1. Its decomposer is asked to make
     adc-aek its first ready bead.
   - Why: G2, S3 and S4 wait on it.
   - Undo: priority only.
3. **Admin role (09 A-70), provisional default for C3/C9/R0:**
   - (1) ConfigMap `adc-admins` in the console namespace, data key `subjects`, one OIDC `sub`
     per line.
   - (2) It is rendered by the chart from the Helm value `auth.adminSubjects` (list).
   - (3) The subject is the ID token's `sub`. The MVP has a single issuer, and Google says to key
     users on `sub`.
   - (4) `auth.adminGroup` (A-23) is **kept beside it**: admin if the person is in the
     whitelist, or if a groups claim is configured and contains the admin group. Keeping it does
     not drop scope.
   - Why: it is the smallest reading of the owner's words, and the names are easy to change.
   - Other choices: email instead of `sub` is a one-line change in the resolver. A ConfigMap
     written outside the chart means dropping one template. Removing the group rule deletes code
     (see D-4).
   - Cost: small. The rework is in pkg/authz role resolution and one chart template.
4. **Credential value change to Vault (09 A-59, A-60), provisional default for C12:**
   - A-59 option (a): the `write-value` commit also bumps an annotation
     `force-sync: "<valueVersion>"` on the PushSecret, the same mechanism the ExternalSecrets
     already use. This also clears a sticky `SourceDeleted` (A-62).
   - A-60: ArgoCD sync waves. The PushSecret goes in an earlier wave than the consumer
     ExternalSecrets.
   - Why: no new periodic Vault traffic and no drift-repair behaviour that nobody asked for. Both
     are annotations on generated manifests.
   - S1/S2 smoke must check that the consumer gets the new value. If ArgoCD's health check for
     PushSecret does not order the waves, S1 raises it.
   - Other choices: (b) a short `refreshInterval` is a constant in the generator.
   - Cost: small (goldens and one generator function).
5. **Chart vs. platform ownership (decisions B, C, D, J of 2026-12-12; Q-63; runtime
   namespace), provisional default for C9:**
   - The chart does **not** render the namespaces `adc-system` and `adc-runtime`. The platform
     creates them (`platform/netpol`, `platform/net`, `platform/gateway` already do).
   - cloudflared belongs to the platform. MVP values set `ingress.cloudflareTunnel.enabled=false`.
   - `adc-edge` serves the tunnel on Service port 80, the port the existing tunnel forwards to.
   - The console is installed in `adc-system`, the side Gateways' namespace, so listeners stay
     `from: Same` (Q-63 option a; matches owner-approved decision 5 of adc-njl.1).
   - Why: this matches the platform that already runs. The alternatives move working platform
     code into the chart.
   - Cost if reversed: moderate. It means chart templates plus removing the platform steps.
6. **`gitRepositories.cloneRoot` default:** `/data/workspace/repos` instead of the proposed
   `/tmp/repos` (05 DM-Q-8; SP-21: only `/data/workspace` survives a turn). *Superseded
   2026-12-14 by the owner (`00` §24.2): `/data/adc/repos` — all of `/data` persists;
   `/data/workspace` is kagent's.*
   - Applies to: C9 values and the C14 prompt section.
   - Undo: one default value plus goldens.
7. **Webhook and proxy defaults where 09 §A is open:** C15 and C7 build what the docs say today
   and leave each option behind a single constant or value.
   - A-51: `maxBytes` as one constant, 16Mi as in the spike.
   - A-52: lossy UTF-8 as today.
   - A-53: pass-through.
   - Q-60: `uuid()`.
   - A-49: keep signing, `iss` a fixed constant.
   - A-50: always strip `X-Share-Token`.
   - Q-61: no keep-alive.
   - Q-62: forwarding headers passed as they arrive, nothing trusted.
   - Why: each is the current text or the no-code option, and each answer changes one constant.
8. **Runtime items with a no-code default (C13):**
   - A-66: a removed Runtime Agent's conversations are left to kagent.
   - A-67: a Prompt edit reaches new conversations only.
   - A-71: a blank `maxTokens` leaves the value to the runtime (8192).
   - Why: this is the behaviour SP-17, SP-18 and SP-34 observed with no console code.
   - If the owner wants otherwise: new work in C13 (delete or restart logic).
9. **Epic guidance rewritten.** The SPIKE SENSITIVITIES of C3, C7, C12, C13, C14, C15, C9 and
   the scope text of S1, S2 and S3 now state the G1 results and the defaults above.
   - Fixes made at the same time: C15's scope no longer says "a mode not served returns 400"
     (withdrawn by A-41) or "DNS hand-off" state (SP-29: hostnames only). S3 names
     `mvp.int.shareplay.com` / `adc-api.shareplay.com` (adc-njl.1) instead of
     `int.shareplay.com`, and notes the Cloudflare ~125 s limit for sync calls through the
     tunnel. The C15 title now says "hostnames" instead of "DNS hand-off".
   - Undo: edit the bead text.

10. **Suggested answers for adc-tiy.5 (stub-llm `#script:git`).** These were posted as a comment
    only; the bead belongs to the agent working on the test environment.
    - Clone URL and directory: taken from the `git.<c>` section of the system prompt the stub
      receives. That is what the S2 check is meant to test.
    - Push: `HEAD:refs/heads/<branch>`, without a new commit. This is what SP-21 did, and it
      avoids the open commit identity.
    - Calls: clone and push run as two calls of one context under `/data/workspace/repos`.
    - Why: these answers follow SP-21 and need no owner answer about the agent's git identity.
    - Cost if changed: the stub's directive parser only.

## D. Proposals not applied (they drop MVP scope; owner's call)

*All settled 2026-12-14: D1, D2 answered (Review B item 2: `temperature`/`topP`/`topK` and
`tls.disableVerify` dropped, `00` §26.2); D3 answered (`in: query` offered, `00` §25, §26.2);
D4 answered (Review A item 3: whitelist added, `auth.adminGroup` stays, `00` §26.1); D5 answered
(`00` §26.3 item 4); D6 accepted (dev environment, agents decide; README "Accepted").*

1. A-68: remove `temperature`, `topP` and `topK` from the shipped Anthropic fields. The Anthropic
   API rejects each of them for every shipped model id (SP-34). Until decided, C9 ships them as
   documented.
2. A-69: remove `tls.disableVerify` from `models.commonFields`. It has no effect behind
   Substrate's egress gateway (SP-34). Until decided, it stays.
3. A-56: do not offer `in: query` for Connection credentials. It can be expressed, but it
   re-serialises the client query and may show in traces. Until decided, C14 keeps it in scope;
   the OpenAPI omission is on R0 (adc-mee, question 8).
4. A-70 (4): replace `auth.adminGroup` with the whitelist, since no MVP IdP sends groups. Until
   decided, both are kept (C-3).
5. A-57: say in the chart that git and S3 skill sources in `defaultTemplate` do not work on
   kagent v1.1.0-beta1 (only OCI). This would be documentation only.
6. After G2, retire the dev cluster `agent-dev-console-dev` (about 6 GB on the host) once
   adc-6qj.1 is settled or dropped. The wave-2 spikes are its last users.

## E. Needs owner

- Answers to 09 §A A-49…A-71 and Q-60…Q-64 (adc-f2v.1). The defaults above hold until then.
  *Answered, accepted or withdrawn 2026-12-14 (`00` §24, §26).*
- Agent git commit identity (SP-21). No default was chosen: the S2 smoke pushes `HEAD` without a
  new commit, as SP-21 did, so nothing waits on it. *Answered 2026-12-14 (Review C item 5):
  author/committer = the Worker name, bead adc-6yi.9.*
