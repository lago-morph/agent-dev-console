# adc-eye.8 — AC-NEUT cleanup: GitOps criteria renamed, AC-NEUT-05 withdrawn

From the research on adc-dqr.6 and `docs/00` §32 (kagent is the only runtime). AC-NEUT-02 / -03,
NFR-010, IT-API-08, IT-UI-15 and `docs/05` I-6 are untouched: they wait for owner question 1 on
adc-dqr.6.

1. ACCEPTED: Moved, not renumbered in place. AC-NEUT-01 / -04 / -06 become AC-GITOPS-15 / -16 /
   -17 in `docs/08` §5.12 with a "Moved … formerly AC-NEUT-0x" line; the old headers stay in
   §5.17 as "(moved)" stubs so references in history files resolve. The §5.0 inventory counts the
   old IDs as withdrawn under AC-NEUT (total IDs 320 → 323, active 199 → 198 because of AC-NEUT-05).
   Other choice: drop the stubs; minutes.
2. ACCEPTED: Traces. AC-GITOPS-15 no longer traces NFR-010 and AC-GITOPS-16 no longer traces
   NFR-011 (neither checks runtime neutrality or translation confinement); AC-GITOPS-17 keeps
   NFR-011 (persistence confined to the Storage Backend). The §7 rows of FR-070, -077, -079, -142
   lose AC-NEUT-05; NFR-012 is marked withdrawn there. Other choice: keep the traces; minutes.
3. ACCEPTED: `docs/07` IT-GIT-02 and IT-SWAP-03 name the new IDs in their trace column (outside
   the bead's listed paths; trace-only edits so that no stale AC-NEUT-01/06 reference is left).
   `docs/08` §10 item 11 is renamed "GitOps storage and runtime-free API" and lists AC-GITOPS-15.
