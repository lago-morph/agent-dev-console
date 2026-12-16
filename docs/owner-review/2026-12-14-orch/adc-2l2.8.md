# adc-2l2.8 — Connection form: a credential slot per origin

1. ACCEPTED: **"No credential" as an explicit choice.** The bead text says an "Inject a
   credential" checkbox per origin. Chose two radio buttons per origin, "No credential" /
   "Inject a credential" (default "No credential"), so the absence of a credential is a visible
   choice. Otherwise: one checkbox. Rework: one component.
2. ACCEPTED: **Errors at the origin card.** The object page passes the last save error to the
   form (`FormContext.error`); the Connection form shows field errors under
   `spec.egress.origins[i].credential` and 403 Admin relate violations whose role is
   `credential.connection[<origin>]` (the legacy `credential.connection`: every origin) on that
   origin's card, in addition to the error box under the form. A role names the origin by its
   stored name, so a renamed origin still gets its message. Rework: small.
3. ACCEPTED: **Lock source.** An origin's credential is locked for a user when its stored
   binding has `adminRelate` or `allowedActions.protectedAssociations` lists its role (legacy
   role: every origin). Rework: one function.
