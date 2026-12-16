# adc-0ob.5 — Outstanding beads up to date with release 0.1

Check of every non-closed bead (2026-12-16: 43 open, 3 in progress, none deferred or blocked)
against release 0.1 (MVP + per-origin Connection credentials, `00` §31; Credentials
adminConnect by default, `00` §30; session viewer; act as user; phone layout). Most ideas were
written on 2026-12-16 with 0.1 in view and need nothing. Mechanical updates were made as dated
notes on the beads (listed in the bead comment of adc-0ob.5). Placement questions below are
proposals only; nothing was moved.

1. OWNER: Outgoing webhooks (adc-2l2.2) sit in release 0.2, but the owner's comment of
   2026-12-15 on the bead moved them to "Reassess after kagent 1.2" (adc-6fg): signing likely
   belongs in kagent's own egress agentgateway, so nothing console-side is designed before
   kagent 1.2. The 0.2 placement on 2026-12-16 (roadmap) does not say whether it overrides
   that comment. Options: (a) keep in 0.2 and analyse now, independent of kagent 1.2;
   (b) move under adc-6fg / release 0.4 (adc-tpe) with the kagent 1.2 work. Proposal: (b),
   following the 2026-12-15 comment, unless the owner wants the analysis early. Rework: one
   `bd update --parent`.
2. ACCEPTED (proposal, not applied): The epic "Reassess after kagent 1.2" (adc-6fg, with the
   same-origin decision adc-6fg.1) is a child of release 0.3, while release 0.4 (adc-tpe) is
   "changes once kagent 1.2 is released" and adc-tpe.1 depends on adc-6fg.1. Proposal: make
   adc-6fg a child of adc-tpe (the reassessment and the changes come with kagent 1.2), or fold
   its child adc-6fg.1 into adc-tpe and close adc-6fg. Kept in 0.3 for now: if kagent 1.2
   ships during 0.3, the reassessment may well start there. Rework: one `bd update --parent`.
3. ACCEPTED (proposal, not applied): Orphans. Not in any release or the backlog: the spike
   epic adc-6qj (31 of 32 children closed) and its last child adc-6qj.30 (P3: make five spike
   suites pointable at another cluster; nothing in 0.1 needs it, adc-njl.14 ran SP-15/SP-24 on
   the MVP cluster without it). Proposal: move adc-6qj.30 to the backlog adc-bqu (test
   tooling, no release need) and close adc-6qj as done (all MVP spikes ran). Alternative:
   close adc-6qj.30 as not needed. Rework: none either way (re-open or re-parent).
4. ACCEPTED: The release-check beads of 0.2-0.4 (adc-dqr.15, adc-4gq.9, adc-tpe.3) copy item 8
   ("README.md becomes a marketing README") from the 0.1 checklist; after 0.1 it means "keep
   it current". Added as a dated note on each; checklist text unchanged.
5. ACCEPTED: The label `post-mvp` on adc-2l2.2, adc-6fg and adc-6fg.1 (and `mvp` on adc-6qj.30)
   predates the release epics; a bead's release is its parent. Left as they are (history, the
   roadmap ignores them); drop them only if the owner wants clean labels.
