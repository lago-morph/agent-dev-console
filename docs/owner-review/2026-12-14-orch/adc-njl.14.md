# adc-njl.14: spike suites as platform checks on the MVP cluster (2026-12-14)

1. ACCEPTED: **How SP-15 and SP-24 were pointed at the MVP cluster without editing them.** The
   suites hard-code the dev context, the dev Vault keys file and store `adc-store`. Options: (a)
   record all as not run until adc-6qj.30 parameterises them; (b) run them unchanged with the
   environment redirected (a kubeconfig holding only the MVP cluster under the dev context name,
   `HOME` pointing at a directory with the MVP keys file, a temporary store `adc-store` copied
   from `platform-store`). Chose (b) for the two in-cluster suites: real verdicts now, the
   kubeconfig cannot reach the dev cluster, nothing in test/spikes changed. SP-16, SP-29 and
   SP-30 were not run: they touch dev Cloudflare objects (tunnel, owner ids, hostnames) or need
   the chart's Gateways. If the owner prefers (a): drop the two rows; no rework.
