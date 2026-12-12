# SP-19 results: agentgateway query-parameter credential injection (V-7, GAP-13)

Bead adc-6qj.16. Date: 2026-12-11 (cluster clock 2026-12-12 UTC). Re-run: `./run.sh`
(25 PASS / 0 FAIL, plus OBSERVED lines); clean up: `./run.sh cleanup`.

## Versions

```
$ kubectl -n agentgateway-system get deploy -o jsonpath=...image
agentgateway cr.agentgateway.dev/controller:v1.8.1
$ kubectl -n spike-sp19 get deploy sp19-egress -o jsonpath=...image     # proxy
cr.agentgateway.dev/agentgateway:v1.8.1
Kubernetes v1.37.0 (kind), Gateway API v1.7.0 standard; origin adc-stubs/echo-origin (adc-stub-echo-origin:dev)
```

Source read: `github.com/agentgateway/agentgateway` tag `v1.8.1` (commit b22a72a), read only.

## Setup (manifests/)

Own Gateway `spike-sp19/sp19-egress` (GatewayClass `agentgateway`, ClusterIP via
`AgentgatewayParameters sp19-clusterip`, listener `http` :8080, same-namespace routes), shaped like
`adc-egress`. One `AgentgatewayBackend sp19-echo` (echo-origin :443, TLS, SNI `echo-a.test`, CA
ConfigMap `sp19-private-ca` copied from `adc-system/adc-private-ca`). Per case one `HTTPRoute
sp19-<case>` in the `06` §3.4 shape (one rule `all`, one `PathPrefix /c/sp19/<case>` match,
`URLRewrite {hostname, ReplacePrefixMatch: /}`, `RequestHeaderModifier remove
X-ADC-Gateway-Token`) and one `AgentgatewayPolicy sp19-<case>-cred` targeting the whole route
with `backend.auth`. Client: `probe.py` run in `adc-stubs/a2a-caller` with `http.client` (request
target sent byte for byte); the target received by echo-origin is read from its records by a
per-request marker header.

## Questions and observed facts

### 1. The field (V-7)

`AgentgatewayPolicy.spec.backend.auth.location.queryParameter.name` (string, 1–256 chars, no
pattern). `location` is a one-of `header {name, prefix}` / `queryParameter {name}` / `cookie
{name}` (CEL: exactly one), allowed only with `key`, `secretRef` or `passthrough`. **There is no
`prefix` for `queryParameter`** (or `cookie`). The same location type is used by the list
`backend.auth.credentials[] {secretRef, location}` (additional credentials, can be combined with
a primary kind).

```
$ kubectl get crd agentgatewaypolicies.agentgateway.dev -o json | jq '...backend.properties.auth.properties.location'
"description": "Where backend credentials are inserted. If omitted, credentials are written to the
 `Authorization` header with the `Bearer ` prefix. ..."
properties: cookie{name}, header{name,prefix}, queryParameter{name}
x-kubernetes-validations: exactly one of the fields in [header queryParameter cookie] must be set
```

Proxy: `crates/agentgateway/src/http/auth/mod.rs` `AuthorizationLocation::QueryParameter` →
`insert` calls `http::modify_query_parameters(uri, [(name, value)], [])`
(`crates/agentgateway/src/http/mod.rs`), which parses the whole query with `form_urlencoded`,
removes **every** pair whose decoded name equals `name`, appends `(name, value)` and re-serializes
**all pairs** with `form_urlencoded::Serializer`.

Generated shape that works (case `plain`, PASS):

```yaml
spec:
  targetRefs: [{group: gateway.networking.k8s.io, kind: HTTPRoute, name: <c>-<o>}]
  backend:
    auth:
      secretRef: {name: adc-cred-<cred>, key: value}
      location: {queryParameter: {name: <binding name>}}
```

`GET /c/sp19/plain/v1/x` → origin received `/v1/x?api_key=sp19-plain-token-AAA`; with `?q=1` →
`/v1/x?q=1&api_key=sp19-plain-token-AAA`. No `Authorization` header is added. The
`credentials[]` form gives the same result (`/x?q=1&api_key=sp19-cred2-token`).

### 2. Client sends a parameter with the same name

Overwritten, never duplicated. All occurrences are removed and the injected one is appended at
the end.

| sent | received |
|---|---|
| `?api_key=CLIENT` | `?api_key=sp19-plain-token-AAA` |
| `?api_key=C1&z=2&api_key=C2` | `?z=2&api_key=sp19-plain-token-AAA` |
| `?API_KEY=c&api_key` | `?API_KEY=c&api_key=sp19-plain-token-AAA` (match is case-sensitive) |
| `?api%5Fkey=enc` | `?api_key=sp19-plain-token-AAA` (match on the percent-decoded name) |

### 3. Encoding of the token

The value is `application/x-www-form-urlencoded`-encoded: unreserved only `A-Za-z0-9*-._`,
space → `+`, everything else `%XX` of UTF-8 (incl. `~` → `%7E`). The stored value is treated as
raw text, so an already-encoded value is encoded again.

```
token  a b+c&d=e/f?g#h%i~j;k,l:m@n$o!p'q(r)s*t"u<v>w[x]y{z}|^`\-é
sent   ?api_key=a+b%2Bc%26d%3De%2Ff%3Fg%23h%25i%7Ej%3Bk%2Cl%3Am%40n%24o%21p%27q%28r%29s*t%22u%3Cv%3Ew%5Bx%5Dy%7Bz%7D%7C%5E%60%5C-%C3%A9
token  abc%2Fdef%20ghi          → ?api_key=abc%252Fdef%2520ghi
token  "  sp19-spaced  \n"      → ?api_key=sp19-spaced   (controller TrimSpace, kubeutils.GetSecretDataValue)
```

The origin decodes the token correctly only if it decodes the query as form data (`+` = space).
For tokens made of `[A-Za-z0-9._-]` (most API keys) the bytes are identical either way.

### 4. Side effect: the client's whole query string is re-serialized

Only when a query-parameter location is configured (header location and no policy: query
forwarded byte for byte, PASS). With it, other parameters are decoded and re-encoded:

```
sent      /c/sp19/plain/x?b=2&a=1&c=%20&d&e=a+b&f=%7E&g=%2F&h=;&i=%C3%A9&j=x=y&&k=
received  /x?b=2&a=1&c=+&d=&e=a+b&f=%7E&g=%2F&h=%3B&i=%C3%A9&j=x%3Dy&k=&api_key=sp19-plain-token-AAA
sent      /c/sp19/plain/x?q=%FF          received  /x?q=%EF%BF%BD&api_key=...   (invalid UTF-8 → U+FFFD)
sent      /c/sp19/plain/a%2Fb//c;d?x=1   received  /a%2Fb//c;d?x=1&api_key=...  (path untouched)
```

Order is kept; `%20` → `+`, `d` → `d=`, empty pairs (`&&`) dropped, `;` `=` in values encoded,
non-UTF-8 bytes replaced. Harmless for origins that parse form-style queries; it changes the
bytes for origins that sign or compare the raw query, treat `+` literally, or take binary
values.

### 5. Missing Secret / missing key (from SP-39's note)

The request is **still forwarded (200)** with the parameter set to the **empty string** — the
client's own value is removed, the credential is not sent. The policy stays
`Accepted=True` with reason `PartiallyValid`:

```
missing Secret  sent ?api_key=CLIENT&q=1 → received /x?q=1&api_key=
                status: Accepted=True/PartiallyValid: secret spike-sp19/sp19-absent not found
missing key     sent ?api_key=CLIENT     → received /x?api_key=
                status: Accepted=True/PartiallyValid: secret spike-sp19/sp19-cred missing nope value
Secret deleted  → next request /x?api_key= ; status PartiallyValid "secret spike-sp19/sp19-rot not found"
Secret created later → picked up (/x?api_key=sp19-late-created), status back to Valid
```

Source: `controller/pkg/agentgateway/plugins/backend_policies.go` `translateBackendAuth`: on a
resolve error or missing/empty value it appends an error but still emits a `Key` with empty
`Secret`; the proxy inserts `""` (`BackendAuthValue::Static` always resolves).

### 6. Rotation

Changing the Secret data is applied without restart; the first request after the patch (≤ ~1 s,
incl. `kubectl exec` start; poll elapsed 0.11–0.16 s) already carried the new value
(`sp19-rot-v1` → `sp19-rot-v2`).

### 7. Logging

The gateway access log records the client's `http.path` (pre-injection, e.g.
`http.path=/c/sp19/missing/x?api_key=CLIENT`); the injected token never appeared in the
gateway log (grep count 0). A client-sent value with the same name *is* logged.

## Conclusion

`in: query` **can be expressed** in agentgateway v1.8.1:
`backend.auth.location.queryParameter.name`, same `secretRef` as the header binding. It
overwrites (never duplicates) a client-sent parameter of that name, rotates live, and URL-encodes
the token form-style. Limits: no prefix/format text for query (value only); the whole query is
re-serialized form-style; a missing Secret/key does not block the request (empty value sent,
policy only `PartiallyValid`) — same code path as header bindings.

## Can now be written

* `06` §3.4 `credential` row / V-7 / GAP-13: `in: query` → `backend.auth.secretRef {name, key}` +
  `backend.auth.location.queryParameter {name: <binding name>}` on `AgentgatewayPolicy <c>-<o>-cred`
  (same targeting as header). V-7 answered; GAP-13 closed as "supported".
* `05`/`04` binding validation: for `in: query`, `format` must be exactly `{{value}}` (no text
  around it; agentgateway has no query prefix) — CEL/API reject otherwise; or the binding has no
  `format` for query. Document: value is form-urlencoded by the gateway (the stored value must
  be the raw token; DM-Q-24 "as stored" holds for the decoded value), whitespace trimmed.
* `07` IT-RA-07 (query): golden = the policy shape above. IT-EGW-09 (query): unblock; expected
  `?…&<name>=<form-encoded value>` appended last, client same-name parameter replaced; drop the
  "route not generated + `NotSupported`" expectation.
* Missing-credential behaviour (applies to header bindings too): the console must not rely on
  agentgateway to fail closed; status to surface = policy `Accepted` reason `PartiallyValid`
  with message `secret <ns>/<name> not found` / `missing <key> value`.

## Still open / for the owner

* Decide whether the query re-serialization of other client parameters (§4) is acceptable or
  must be documented as a limitation of `in: query` (affects signed-URL style APIs).
* Decide whether a missing Secret should be fail-closed (e.g. console withholds the route until
  the Secret exists, or an extra deny policy); agentgateway itself forwards with an empty value.
* Not tested: whether OTel spans on the shared `adc-egress` (tracing policy) record the upstream
  URL with the injected token (only the access log was checked, on this spike's Gateway).
