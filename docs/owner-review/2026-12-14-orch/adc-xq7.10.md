# adc-xq7.10: docs aligned with the owner answers of `00` §24-§26

Docs-only alignment. Decisions taken while rewording (none changes scope):

1. ACCEPTED: where the A-66 text lives. `00` §26.3 item 2 says "UI-15 / UI-40". A deletable
   Worker has no Runtime Agents (UC-13, r8), so the delete confirmation (UI-15) never removes one;
   the text "removing a Model removes its Runtime Agent; its conversations are left to the
   runtime" is put in UI-40 (the Worker page that lists the relationships to remove) and UI-15
   points to it. Rework if the owner wants it elsewhere: one sentence in `02`.
2. ACCEPTED: `04` §9.1 now shows `auth.adminSubjects` (it already existed in the chart) and
   `ingress.gateway.listenerPort: 80` (B7). The chart `charts/adc/values.yaml` still has
   `listenerPort: 8443`; that is C9's path, not changed here (follow-up bead adc-b82 below).
3. ACCEPTED: `07` §0 "On hold" column set to 0 for every suite (the 14 rows, incl. the stale
   IT-TEL count, are written to the answers); IT-AUTHN-05, IT-HELM-21 and AC-AUTH-03 now test both
   the `adc-admins` whitelist and `auth.adminGroup` with `groupsClaim` set.
