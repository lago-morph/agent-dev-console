# adc-njl.17: the platform stops creating adc-system and adc-runtime (2026-12-14)

1. ACCEPTED: **Order: the platform applies the chart's Namespaces first, with Helm ownership.**
   Options: (a) a new first area `namespaces` renders `templates/namespaces.yaml` of charts/adc
   with the MVP values and applies it with the `meta.helm.sh/release-*` annotations, so the
   later `helm install adc` adopts the namespaces; (b) `helm install adc` before the platform
   (the console's pods would start without the NetworkPolicies, Certificate, Vault entries);
   (c) a two-step chart install (namespaces-only release). Chose (a): the namespaces come from
   the chart itself, nothing else changes in the chart, and the platform objects exist before
   the console's pods. If the owner prefers (c): replace `namespaces/install.sh` by a helm
   install with a values switch in the chart (small).
2. ACCEPTED: **ServiceAccount and WorkerPool `kagent-default` stay in platform/gateway**
   (`manifests/runtime.yaml`). They are Substrate runtime configuration that kagent needs, pinned
   to the worker image of `platform/versions.yaml`; moving them to the chart would put
   Substrate types into it. If the owner wants them in the chart: move the manifest (small).
3. ACCEPTED: **No second rebuild from nothing for this bead.** Verified by adopting the existing
   namespaces, deleting `adc-runtime` and re-running `up.sh` + `smoke.sh` (PLATFORM PASS). A
   full rebuild would issue a fourth Let's Encrypt production certificate this week (limit 5).
