# adc-njl.13: scripted rebuild of the MVP platform (2026-12-14)

## Needs owner

1. **Go-ahead to delete and rebuild `agent-dev-console-mvp` from nothing.** The bead's "Done
   when" needs a run on a host without the cluster. On 2026-12-14 `platform/up.sh` converged the
   existing cluster in place and `platform/smoke.sh` passed every area (PLATFORM PASS, 213 PASS,
   PR #75), so the cluster was not broken and was not deleted (the deletion was authorised only
   for that case). A rebuild costs about 10 minutes, a third Let's Encrypt production
   certificate for `*.mvp.int.shareplay.com` this week (limit 5), a new Vault (old master-secrets
   file moved aside) and a new console OAuth client id. Steps: `platform/README.md`, "Rebuild,
   restart and the values of the MVP install". adc-njl.14 waits on this bead.

   **Done 2026-12-14** with the owner's go (given to the orchestrator): cluster deleted and
   rebuilt, results in `platform/README.md`. New console OAuth client id
   `671de67937c609341199c4c0f37be7bd` (also in `charts/adc/ci/values-mvp.yaml`).

## Decisions

1. ACCEPTED: **Fixes outside platform/ made in this PR.** `test/stubs/deploy/install.sh` waits for
   echo-origin's https listener (its smoke failed right after a fresh install);
   `charts/adc/ci/values-mvp.yaml` gets the new client id (the old client no longer exists).
   Otherwise: separate beads in C10 / C9 for one-line changes.
