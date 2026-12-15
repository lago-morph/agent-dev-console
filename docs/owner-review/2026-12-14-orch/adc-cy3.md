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
4. **ACCEPTED: the S1 smoke signs in against a test IdP, not Cloudflare (bead adc-cy3.2).**
   `docs/10` §2 says slice smoke uses "the real IdP", but Sign in with Cloudflare needs a person
   in a browser and sends no groups claim, while AC-AUTH-03/-04 need the scripted identities
   and groups of `docs/08` §3.1/§3.2 ("OIDC IdP (test realm)"). Chose: a small stub IdP
   `mock-oidc` in `adc-stubs` and an overlay `test/smoke/s1/values-smoke.yaml` that points
   `auth.oidc` at it for the smoke install; Cloudflare stays the owner's manual sign-in
   (`docs/10` §7 item 6). Nothing in the console changes for it. Alternative (a Keycloak or Dex
   test realm) costs a platform area; swapping later only changes the overlay and `login` in
   `test/smoke/console.bash`.
5. **ACCEPTED: parts of the S1 rows left out of the smoke.** AC-INST-01: the console's metrics
   in Thanos (no OTLP metrics backend query in the MVP smoke) and the proxy's `404` on the
   internal base URL (the internal hostname is published by external-dns only once an Endpoint
   route exists; S3 covers unknown-Endpoint `404`s, AC-ENDPOINT-08). AC-AUTH-03: the helm
   upgrades that change the admin group or add a subject later (the smoke does not change the
   install; the subject list is checked with `dave`, listed at install). AC-WORKER-23: the
   Endpoint URL part (S3). IT-ESO-08 (Vault audit): the console holds no Vault token at all.
6. **ACCEPTED: Vault is checked through ESO only.** The harness has no Vault token: a probe
   ExternalSecret in namespace `adc-smoke-s1` reads a Credential's path (value compared by
   hash); after a delete, ESO's "Secret does not exist" for a new probe shows the path is gone
   (SP-24: ESO removes the whole path).
7. **ACCEPTED (observation for R1): a Model can be deleted only after its Credential is swapped
   for a `secretRef`.** By `00` §20.3 an object that holds a relationship is in use, and a Model
   must hold exactly one of `credentialRef` / `secretRef`; so deleting a Model whose key is a
   console Credential needs an edit to a `secretRef` first (the smoke does this). Same for an
   Endpoint of type `bearer-token` (switch to `open` first). As specified; listed for review R1.
