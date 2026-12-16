# adc-0ob.6 — only admins set or change a secretRef (docs/00 §33)

1. ACCEPTED: new 403 reason `secretRefAdminOnly` (resource = the containing object, association =
   the slot, no target) instead of reusing `flagsAdminOnly`, so the UI can say what was refused.
   Other choice: reuse a code; rework: small (engine constant, OpenAPI enum, UI text).
2. ACCEPTED: "change" includes removing a secretRef (switching the slot to a Credential, "No
   credential", removing the Connection origin carrying it, an Endpoint type change to `open`).
   Deleting the whole object stays adminEdit only. Rework if the owner wants removal free: drop
   the "before" half of the match in `pkg/authz/engine.go` secretRefReasons (one line, tests).
3. ACCEPTED: slots are matched by role class + secretRef, like the Admin relate locks
   (DM-INV-12): a user may rename the origin that carries a secretRef. Because a user who may
   edit the Connection can change origin URLs anyway, per-origin matching would add nothing.
4. ANSWERED (owner 2026-12-16, `docs/00` §34 item 5: keep as is, no feature to block it; admins
   must be aware, documented in `docs/install/README.md` §2 and `charts/adc/values.yaml`). Was
   OWNER (security posture, residual): a user who may edit an object (adminEdit unset) can still
   change **where** its credential is sent (Model baseUrl, Connection origin URL, GitRepository
   url), including a secretRef an admin set. FR-193 keeps destinations out of every lock, and the
   decision covered only setting/changing the secretRef, so this is unchanged and documented in
   the `charts/adc/values.yaml` comment ("keep adminEdit set on objects whose credential users
   must not be able to redirect"). Option: also make a destination change admin-only on an object
   whose slot holds a secretRef (about half a day with tests).
