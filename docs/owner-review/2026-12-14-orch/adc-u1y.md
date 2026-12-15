# R3 readiness review (adc-u1y): provisional decisions

1. ACCEPTED: The real GitHub webhook delivery (AC-ENDPOINT-37) needs no owner token. The host's
   `gh` login can create and delete hooks on `lago-morph/adc-gitops-mvp` (probe hook created and
   deleted 2026-12-15), so ACC creates the hook, records one delivery and deletes it. Rework if
   the owner prefers a separate token: one file and one line in the ACC bead.
2. ACCEPTED: One token per first Connection (T2-T4) and one read-only Contents token (T1) shared
   by AC-GITREPO-15 and the Git provider Connection; repositories `agent-dev-console` (and
   `adc-gitops-mvp` for T1). Least privilege per Connection; the owner can name other
   repositories. Checklist: `docs/install/acceptance-owner-checklist.md`.
3. ACCEPTED: The non-admin manual check (`docs/10` §7 item 6) is done by taking the owner off the
   admin list for a moment, not with a second Cloudflare account.
4. ACCEPTED: The R3 gaps are written as R3 notes on adc-cqp for its Decompose bead (adc-7uv),
   which creates the beads; R3 creates none (beads just in time, AGENTS.md).
5. ACCEPTED: The release candidate (`docs/10` §7) can name the digests of the kind-loaded
   `:dev` images and the harness image in the in-cluster registry; publishing to GHCR is not
   required by §7 (cy3 decision 2 left it to ACC). Rework if published images are wanted: a
   workflow and two values.
