# S1 slice (adc-cy3): provisional decisions

Log of the S1 slice (console to git on the MVP cluster `kind-agent-dev-console-mvp`). Items
marked ACCEPTED are recorded, not reviewed.

1. **ACCEPTED: the Inbound Auth Proxy's signing key comes from the platform (bead adc-cy3.1).**
   Question: the chart's ExternalSecret reads `adc/inbound-identity-key` (property `value`), but
   nothing wrote that Vault entry, so the proxy pods could not start on the first install.
   Options: (a) the platform's `vault/install.sh` writes a random key once; (b) the chart
   generates the key itself (a Helm-made Secret, no ESO). Chose (a): the chart keeps its
   "every secret is a reference" rule (AC-INST-02) and the platform already writes the other
   install-time secrets (GitOps token, OIDC client secret). If (b) is wanted: drop the step and
   switch `identityJwt.signingKey.externalSecret.enabled` off with a chart-made Secret; small.
2. **ACCEPTED: MVP image references are `adc-console:dev` and `adc-inbound-proxy:dev`, kind-loaded
   (bead adc-cy3.1).** `values-mvp.yaml` named no console or proxy image, so the chart's default
   `<repo>:0.0.0` could not be pulled. The Dockerfiles already tag `:dev`; plain pods take a
   `kind load`ed image (only the harness needs the in-cluster registry). A published,
   digest-pinned image is the release work of ACC; changing it is one value each.
3. **ACCEPTED: the first start makes two commits (init, then regenerate).** AC-INST-06 asks for
   the layout "in exactly one commit"; the console's init commit holds only the layout, and a
   second commit writes the generated (empty) routing table the proxy reads. The smoke checks
   that the console's first commit is exactly the layout. Folding the routing table into the
   init commit would be a C2/C5 change; not worth it for the MVP.
