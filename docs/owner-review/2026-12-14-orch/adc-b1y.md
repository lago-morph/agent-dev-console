# C5 Console API server (adc-b1y): provisional decisions, 2026-12-14

The owner was away; these choices were made so that work could go on. Each item: question,
options, choice, why, what changes if the owner picks otherwise, cost of rework.

## adc-b1y.2 Server skeleton

1. **Problem code of a 405.** A path of the API called with a method that has no operation
   (e.g. `POST /api/v1/models/providers`, IT-API-41 "write verbs 405") must be answered, but
   `Problem.code` (04 §4.3.3) has no value for it.
   Options: (a) 405 with code `notFound` and an `Allow` header; (b) add `methodNotAllowed` to
   the enum (OpenAPI change, C6 regenerates); (c) a plain-text 405.
   Choice: (a). Why: no contract change; the UI never sends such requests.
   If otherwise: (b) is one enum value plus one line in `pkg/api/problem.go` (bead adc-b1y.8).
   Cost: trivial.

2. **Where the login returns to.** `Authenticator.BeginLogin` takes a `returnTo` (R0 item 18),
   but `GET /auth/login` has no parameter in `api/openapi.yaml`.
   Options: (a) query parameter `returnTo`, accepted only as a path of the console (no scheme,
   no host, not `//`), else `/`; (b) always `/`.
   Choice: (a), and the parameter is to be added to the OpenAPI document in adc-b1y.8.
   Why: it is what the interface was changed for; restricting it to local paths prevents an
   open redirect. If otherwise: drop one line. Cost: trivial.

3. **Bad parameters other than a missing `X-ADC-Base-Commit`.** The generated binder rejects
   e.g. a query parameter given twice. Choice: 422 `validation` with field code
   `InvalidParameter` and the parameter name as path (the API has no 400). Cost to change:
   trivial.

4. **`UnavailableError` for `argocd` / `runtime`.** `Problem.code` has no value for them.
   Choice: 503 `internal`. They do not occur on the MVP API paths (ArgoCD status is withdrawn;
   the runtime dependency is only between generator and adapter). Cost: trivial.

5. **Operations not implemented yet** answer 501 `internal` until their bead lands (the
   generated interface must be complete to compile). Removed with the last C5 bead.

6. **Test dependency `github.com/getkin/kin-openapi`** (already in the module graph through
   oapi-codegen) is now a direct requirement in `go.mod` (an F0 path): the API harness validates
   every response against `api/openapi.yaml` with it (IT-API-08). Cost to change: the harness only.
