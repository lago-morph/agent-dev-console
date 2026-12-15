# adc-cqp.6: first Connections of 00 §9 (provisional decisions)

1. ACCEPTED: GHCR login. ghcr.io's registry endpoints accept no PAT directly; only
   `GET /token` with Basic auth tells a valid token from a bogus one (200 vs 403). The Connection
   `ghcr` therefore allows only `GET /token` with format `Basic {{value}}`, and Credential
   `ghcr-read-token` stores base64(`ghcr:<T4>`) instead of the raw token. The agent cannot then
   pull through the same Connection (the gateway would replace its registry bearer); no
   `lago-morph` package exists anyway. Other choice: none in the current CredentialBinding
   (prefix + value only). Rework: none.
2. ACCEPTED: Git provider, read-only, as both variants of 00 §9: GitRepository `adc-gitops-ro`
   (r/o git, AC-GITREPO-15) and Connection `github-repo-ro` (r/o API, GET on both repositories),
   one Credential T1. Rework: delete one of them.
3. ACCEPTED: all four Connections and the GitRepository are attached to the demo Worker `demo`,
   so the owner's demo shows them. Rework: one Worker edit.
4. ACCEPTED: `github-actions` allows GET and POST under `/repos/lago-morph/agent-dev-console/actions`
   (read plus trigger; 00 §9: the distinction is not enforced). `github-issues` allows GET only.
