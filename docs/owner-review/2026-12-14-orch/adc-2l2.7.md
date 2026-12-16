# adc-2l2.7 — Console API: a credential per Connection origin

1. ACCEPTED: **Binding defaults on write.** `api/openapi.yaml` declares defaults for
   `CredentialBinding.in` / `name` / `format` (`header`, `Authorization`, `Bearer {{value}}`), but
   the API rejected a binding that left them out (only the store's codec filled them, on read).
   Chose: the API fills them on every Connection write, for each origin's credential and the
   legacy Connection-level one, so a client may send just `{"credentialRef": {"name": ...}}`.
   Otherwise: drop the fill and mark the three fields required in the OpenAPI; clients send all
   three. Rework: one function.
2. ACCEPTED: **Legacy field marked deprecated.** `ConnectionSpec.credential` carries
   `deprecated: true` (Go and TypeScript generated code mark it) until the cleanup bead
   adc-2l2.10 removes it. Rework: none.
3. ACCEPTED: **Inline Credential in the origin slot** is refused like every other slot (strict
   decode, 422 `validation`, `InvalidSpec`; see adc-cqp item 1), no commit, no Credential.
