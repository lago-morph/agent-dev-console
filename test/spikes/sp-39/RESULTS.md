# SP-39 (V-34): agentgateway builds `Authorization: Basic base64(<username>:<token>)`

Bead adc-6qj.28. Date: 2026-12-12. Namespace `spike-sp39` (own Gateway; deleted after the run).
Re-run: `test/spikes/sp-39/run.sh` (`CLEANUP=1` deletes at the end, `CLEANUP_ONLY=1` only deletes).

## Versions

```
$ kubectl -n agentgateway-system get deploy -o jsonpath='{..image}'
cr.agentgateway.dev/controller:v1.8.1
$ kubectl -n spike-sp39 get deploy sp39-egress -o jsonpath='{..image}'
cr.agentgateway.dev/agentgateway:v1.8.1
Kubernetes v1.37.0, Gateway API v1.7.0 standard; git client alpine/git:latest (git 2.56.1)
```

Source read: agentgateway tag `v1.8.1` (shallow clone).

## Question → fact

**Q: Is there a native basic-auth option on the backend side?** No.
`AgentgatewayPolicy.spec.backend.auth` (`controller/api/v1alpha1/agentgateway/agentgateway_policy_types.go`,
`type BackendAuth`) has `key`, `secretRef`, `passthrough`, `aws`, `azure`, `gcp`,
`oauthTokenExchange`, `crossAppAccess`, `jwtSign`, `location {header{name,prefix}|queryParameter|cookie}`,
`credentials[]`. Nothing builds `user:password`. The only `basicAuthentication` is
`traffic.basicAuthentication`, which *validates* client credentials (htpasswd), not backend injection.
The controller resolves `secretRef` to a static string (`plugins/backend_policies.go`
`translateBackendAuth`, `kubeutils.GetSecretDataValue` = `strings.TrimSpace`).

**Q: Can CEL read a Secret?** No CEL variable exposes Secrets. CEL has `base64.encode` /
`base64Encode` (`crates/celx/src/general.rs`) over bytes or strings.

**Q: Can the two be composed?** Yes. In the proxy, `apply_backend_policies`
(`crates/agentgateway/src/proxy/httpproxy.rs`) applies `backend_auth` first and then the backend
`transformation` on the same request, so a backend-phase transformation sees the header the
backend auth inserted:

```rust
if let Some(auth) = backend_auth { auth::apply_backend_auth(&backend_info, auth, req).await?; }
rp.backend_transformation = transformation.apply("backend transformation", ...)
```

`AgentgatewayPolicy.spec.backend` (`BackendFull`) carries both `auth` and `transformation`, so one
policy (`<c>-git-cred`) holds the whole mapping. Working shape (case A, `manifests/case-a.yaml`):

```yaml
spec:
  targetRefs: [{group: gateway.networking.k8s.io, kind: HTTPRoute, name: <c>-git}]
  backend:
    auth:
      secretRef: {name: <secret>, key: value}          # token as stored
      location: {header: {name: X-ADC-Git-Token}}      # no prefix
    transformation:
      request:
        set:
        - name: Authorization
          value: '"Basic " + base64.encode(bytes("<username>:" + request.headers["x-adc-git-token"]))'
        remove: [X-ADC-Git-Token]
```

Case B (`location.header {name: Authorization}`, no prefix, then `set Authorization` from
`request.headers["authorization"]`) works the same without a temporary header. Case C takes the
username from an HTTPRoute `RequestHeaderModifier set X-ADC-Git-User: <username>` instead of a CEL
string literal (avoids CEL-escaping the username) and removes both headers.

## Evidence (`./run.sh`, echo-origin records, trimmed)

```
PASS     1 case A (temp header + backend transformation): authorization='Basic eC1hY2Nlc3MtdG9rZW46c3AzOUNhbmFyeVRva2VuXzlmM2MyYQ==', temp header removed
PASS     2 case B (Authorization in place): authorization='Basic eC1hY2Nlc3MtdG9rZW46c3AzOUNhbmFyeVRva2VuXzlmM2MyYQ=='
PASS     3 case C (username via route header, client value overridden): authorization='Basic eC1hY2Nlc3MtdG9rZW46c3AzOUNhbmFyeVRva2VuXzlmM2MyYQ=='
PASS     4 client Authorization + X-ADC-Git-Token overwritten by the stored token
PASS     5 POST git-receive-pack: authorization='Basic eC1hY2Nlc3MtdG9rZW46c3AzOUNhbmFyeVRva2VuXzlmM2MyYQ=='
PASS     6 rotation picked up in ~1s, trailing newline trimmed: 'Basic eC1hY2Nlc3MtdG9rZW46c3AzOVJvdGF0ZWRUb2tlbl83N2Ux'
PASS     7 git ls-remote (git client) request carried 'Basic eC1hY2Nlc3MtdG9rZW46c3AzOVJvdGF0ZWRUb2tlbl83N2Ux'
OBSERVED 8 case D (traffic.transformation): authorization='', x-adc-git-token='<token as stored>' (Basic not built; temp header leaks)
OBSERVED 9 case E (Secret missing): policy status 'secret spike-sp39/sp39-missing-secret not found'; request forwarded with authorization='Basic eC1hY2Nlc3MtdG9rZW46' (= base64('x-access-token:'))
PASS     10 token / Basic value not in gateway logs
failures: 0
```

`printf 'x-access-token:sp39CanaryToken_9f3c2a' | base64` = `eC1hY2Nlc3MtdG9rZW46c3AzOUNhbmFyeVRva2VuXzlmM2MyYQ==`
(the token is a fake canary). Full echo record for case A:

```
{"target":"/acme/widgets/info/refs?service=git-upload-pack&m=sp39-a-1","sni":"echo-origin.adc-stubs.svc.cluster.local",
 "headers":[["accept","*/*"],["user-agent","curl/8.14.1"],["authorization","Basic eC1hY2Nlc3MtdG9rZW46c3AzOUNhbmFyeVRva2VuXzlmM2MyYQ=="],["host","echo-origin.adc-stubs.svc.cluster.local"]]}
```

Git client (`git ls-remote` and `git push` through the route to echo-origin, which is not a git
server, so git falls back to the dumb protocol and fails afterwards): every git request recorded
carried the Basic header:

```
["GET","/acme/widgets/info/refs?service=git-upload-pack","git/2.56.1","Basic eC1h…"]
["GET","/acme/widgets/info/refs?service=git-receive-pack","git/2.56.1","Basic eC1h…"]
```

Observations:
* The transformation must be **backend-phase** (`spec.backend.transformation`). In the
  traffic phase (case D) it runs before `backend.auth`: no `Authorization` is built and the token
  leaks to the origin in the temporary header.
* Missing Secret (case E): the policy stays `Accepted=True` with message
  `secret … not found`; the request is **not** rejected — it goes out with
  `Basic base64("<username>:")` (the origin answers 401). Not fail-closed.
* Secret value is trimmed (`TrimSpace`) by the controller; a rotation reached the dataplane within
  seconds without restarting the Gateway pod.
* `secretRef` with the default key `Authorization` strips a `Bearer ` prefix; with `key: value`
  the value is used as stored.

**Side finding (06 §3.5 route shape, not V-34):** the HTTPRoute rule specified in 06 §3.5 (one rule
`git` with two `matches` GET/POST on the same PathPrefix + `URLRewrite ReplacePrefixMatch`) is
rejected by the Gateway API v1.7.0 CRD:

```
HTTPRoute "sp39-a-git" is invalid: spec.rules[0]: Invalid value: When using URLRewrite filter
with path.replacePrefixMatch, exactly one PathPrefix match must be specified
```

The spike used two rules (`git-get`, `git-post`), each one match + the rewrite. The same applies to
06 §3.4 `rules[r]` with "one `matches[]` entry per method" plus `ReplacePrefixMatch` whenever a
rule has more than one method.

## Conclusion

V-34: **yes**. agentgateway v1.8.1 has no native backend basic-auth option, but one
`AgentgatewayPolicy` with `backend.auth.secretRef` (token as stored, injected into a header without
prefix) plus `backend.transformation.request.set Authorization = "Basic " + base64.encode(bytes("<username>:" + request.headers[...]))`
sends exactly `Authorization: Basic base64(<username>:<token>)`. The encoding is done by the
gateway at request time; the console stores the token unencoded and only writes the username
into the policy (DM-Q-24 holds). No product-owner decision on dropping Basic is needed.

## Can now be written

* `06` §3.5 row `auth.scheme: basic` + `username`: `AgentgatewayPolicy <c>-git-cred` with
  `backend.auth.secretRef {name, key}` + `location.header {name: Authorization}` (no prefix) — or a
  temporary header such as `X-ADC-Git-Token` — and `backend.transformation.request.set
  [{name: Authorization, value: '"Basic " + base64.encode(bytes("<username>:" + request.headers["authorization"]))'}]`
  (+ `remove` of the temporary header). Must be backend-phase. The username is either a CEL string
  literal (console must escape `"`/`\`, or restrict usernames to a safe charset; RFC 7617 forbids
  `:`) or set by an HTTPRoute `RequestHeaderModifier` header (case C) and removed in the
  transformation. GAP-40 / V-34 resolved; `06` §8 example `widgets-repo-git-cred` can show the manifest.
* `04` §10.3: the Basic scheme mapping as above.
* `07` IT-EGW-18 (Basic part) and IT-RAG-12 (Basic part): unblocked; expect the policy above and an
  origin-side header equal to `Basic base64(<username>:<stored value>)`, client-supplied
  `Authorization` overwritten, temporary header absent at the origin.
* FR-217, AC-GITREPO-09/-10/-13/-15: Basic scheme feasible with no console-side encoding.

## Still open

* Real smart-HTTP git (`git ls-remote`/`git push` succeeding) against GitHub with a fine-grained
  token on a throwaway repo (00 §21.11) or Gitea: not run — no such token/Gitea was provided. The
  header bytes are proven; acceptance by GitHub of `x-access-token:<token>` Basic is GitHub's
  documented behaviour, not tested here.
* Missing/empty Secret is not fail-closed (request goes out with an empty password). Whether
  that matters (vs. the bearer scheme's behaviour) is a design question, not tested further.
* 06 §3.5 / §3.4 HTTPRoute shape (multiple method matches + `ReplacePrefixMatch` in one rule) is
  invalid under Gateway API v1.7.0 — needs a doc fix (one rule per method, or no method match).
