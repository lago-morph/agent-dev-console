# C12 Credential Store (adc-pyd): provisional decisions, 2026-12-14

Each item: question, options, choice, why, what changes otherwise, cost of rework.

1. ACCEPTED: **Name of the value Secret of a system value (gateway token).** `06` §2.4 item 1
   says the CredentialStore writes "a value Secret in the console namespace" for
   `<secrets.remoteKeyPrefix>gateway-tokens/<a>`, but names no Secret. Options: (a) a
   readable name from the remote key; (b) a hash of the remote key; (c) a new parameter.
   Choice: (a) `credentials.SystemSecretName(remoteKey)` = `adc-sys-` + the remote key
   lower-cased with every character outside `[a-z0-9.-]` replaced by `-` (e.g.
   `adc-sys-adc-gateway-tokens-review-alpha`); the property is the Secret key; other
   properties of that Secret are kept. C14 uses the same function for the PushSecret and, with
   a Kubernetes-backed store, as the remote key. Cost to change: one function.
2. ACCEPTED: **Implementation package.** `pkg/credentials/kubesecret` (client-go
   `kubernetes.Interface` + console namespace), so importers of the interface do not pull
   client-go; name helpers in `pkg/credentials/names.go`. Uses only get/create/update/delete
   on Secrets (`04` §7.5): no patch / server-side apply, no list/watch.
3. ACCEPTED: **IT-SW-02 "0 B" case.** The row says r7 "type checks only; no size bound".
   Choice: an empty value is accepted (no size bound either way). Cost to change: one check.
4. ACCEPTED: **Errors.** Every Kubernetes API failure (incl. Forbidden) is
   `*UnavailableError{kubernetes}` wrapped with the API status reason only (the API server's
   message is dropped so that no value can reach an error string, FR-155); an expired
   deadline is `*TimeoutError`.
5. ACCEPTED: **Who owns what from the suggested split.** The PushSecret / ExternalSecret
   generation and its ESO dry-run are C13's (adc-6yi.2, adc-6yi.6, decision 2 of
   `adc-6yi.md`); the A-59/A-60 provisional default (force-sync on the PushSecret, sync waves)
   became bead adc-6yi.8 in C13. IT-ESO-10 (chart RBAC least privilege) is suggested to C9
   (comment on adc-sl9), because it tests `charts/adc`.
6. ACCEPTED: **No spans in the store.** IT-SW-15 mentions spans `adc.credential.<op>`; no
   component creates spans yet and the interface has nothing to put in them beyond the API
   span. Cost to add: a few lines per method.
