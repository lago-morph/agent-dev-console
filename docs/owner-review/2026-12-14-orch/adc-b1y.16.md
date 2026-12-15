# adc-b1y.16 / adc-pyt.18 — Admin "act as user" toggle (docs/00 §28, FR-241, UI-55)

1. ACCEPTED: Server-side, by request header. The UI sends `X-ADC-Act-As: user`; the API's
   authentication step lowers an admin's role to user for that request, so every decision
   (PolicyEngine, allowedActions, value display/write, flags) is a user's with no per-handler
   code. Other values and a user's header are ignored (downgrade only, never an error). A
   UI-only switch was rejected: it would show user greying while the API still allowed admin
   writes, which is not "user permissions".
2. ACCEPTED: The header is documented once as an API-wide convention in api/openapi.yaml
   (`info.description`), not as a parameter of every operation: that would change every
   generated handler signature for a header no handler reads. Changing it later is a spec edit
   plus `make generate`.
3. ACCEPTED: `GET /me` keeps `role` as the real role and adds a required `actingAsUser`
   boolean, so the UI can show the toggle (admin) and its state.
4. ACCEPTED: Commits keep the admin's subject and get no extra trailer: it is the same person,
   and the commit's content already shows what was done. A trailer can be added later in the
   ObjectStore commit message without data migration.
5. ACCEPTED: The helper `authz.ActAs` and its test sit in pkg/authz (closed epic C3) next to
   the permission-matrix test, which now also runs every user cell for an admin acting as user
   and checks the decisions are identical to the user's.
6. ACCEPTED: The UI keeps the switch per browser in localStorage (like Dark mode, UI-54); it is
   only honoured while /me says the person is admin.
