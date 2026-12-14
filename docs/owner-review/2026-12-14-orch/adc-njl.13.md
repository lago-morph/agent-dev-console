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
