# SP-21 results: this project's harness image (UID 65532; `curl`, `jq`, `git` as generated)

Bead adc-6qj.17 · date 2026-12-12 · cluster `agent-dev-console-dev` · re-run: `./run.sh`
(cleanup: `./run.sh cleanup`) · 09 §B SP-21 / 07 §6 SP-21 · V-28, GAP-27 (resolved), R-23

## Versions (`kubectl get deploy -o jsonpath=…image`, Harness/Agent status)

| Component | Image |
|---|---|
| Harness `adc-runtime/adc-harness` (bead adc-zmy, not modified) | `10.96.200.10:5000/adc-harness@sha256:7582838a5ff5ac511e320844e9d66f40d7eb24658c98e4022c505454e7c27338` = `golang-adk@sha256:58a4d150…` (kagent 1.1.0-beta1) + `apk add curl git jq` (curl 8.23.0, jq 1.8.2, git 2.54.1) |
| kagent controller | `ghcr.io/kagent-dev/kagent/controller:1.1.0-beta1` |
| WorkerPool `kagent-default` (shared, not modified) | `ghcr.io/kagent-dev/substrate/ateworker-gvisor:v1.1.0-rc.1`, sandbox class `gvisor-default` |
| Substrate egress | `atenet-egress` = `cr.agentgateway.dev/agentgateway:v1.7.0` |
| agentgateway (own Gateway `sp21-egress`) | controller + proxy `v1.8.1` |
| git server (`sp21-git`) | `alpine/git:latest` (git 2.56.1) + static `busybox:1.37-musl` httpd CGI |

## Setup (manifests in this directory)

* `servers.yaml` — namespace `spike-sp21`, `sp21-git`: SP-27's smart-HTTP git server extended
  with `git-receive-pack` and a credential check (401 unless `Authorization: Bearer <sp21-cred>`);
  it logs per request `auth=ok|missing|wrong` and `gwtoken=present|absent` (never values).
* `gateway.yaml` — own Gateway `sp21-egress` (ClusterIP :8080, copy of `adc-clusterip`), 06 shape
  (§2.4 api-key check on `X-ADC-Gateway-Token` + strip, §3.4 credential `Authorization: Bearer`):
  * Connection `sp21-api`, origin `echo` → `echo-origin:443` (TLS, private CA): `/c/sp21-api/echo/…`;
  * GitRepository `sp21-repo` (url `http://sp21-git…:8080/cgi-bin/git/repo.git`, bearer) → derived
    route `/c/sp21-repo/git/cgi-bin/git/repo.git` (06 §3.5). Deviations: plain-HTTP origin
    (TLS origination is shown on the echo route) and one `PathPrefix` match without the GET/POST
    method matches (SP-39: several matches + `ReplacePrefixMatch` is rejected).
* `kagent.yaml` — `adc-runtime`: `EgressPolicy sp21-egress` (06 §4, origin = own Gateway, token
  Secret `sp21-gw-token`), `ModelConfig sp21-stub` (stub-llm), `Agent sp21-a` with
  **`harnessRef: adc-harness`**. Agent status: `Accepted ResolvedRefs Compatible Ready
  EgressPoliciesApplied=True`, `status.workloadImage` = the adc-harness digest above.
* Commands run in the agent through kagent's `bash` tool, driven by stub-llm `#script:sh`. The
  multi-line 06 §5.2 clone template is rendered exactly as the console would (Helm default
  `cloneRoot: /tmp/repos`, `.CloneURL` = `<egress>/c/<c>/git<path>`) and shipped base64-encoded
  (stub-llm reads only the `#script:` line), then run with `sh`.
* run.sh generates a fresh gateway token and credential canary per run; output shows `<CRED>`.

## Questions → observed facts

| # | Question | Observed |
|---|---|---|
| u1 | Which user does the agent's shell run as? | `uid=65532(kagent) gid=65532(kagent)`, `HOME=/home/kagent`, cwd `/data/workspace`; `/tmp`, `$HOME`, `/data/workspace` writable. Alpine. |
| u2 | Can the agent install packages? | No: `apk add` → `ERROR: Unable to open log: Permission denied`. |
| t1 | Tools on `PATH` | `/usr/bin/curl` (8.23.0, OpenSSL, nghttp2), `/usr/bin/jq` (1.8.2), `/usr/bin/git` (2.54.1), busybox `wget`; **no** `python3`, `openssl`. |
| c1 | `curl -H "X-ADC-Gateway-Token: kagent-credential-injected" <base>/items/1 \| jq -r .request_id` | Agent printed the origin's `request_id`; echo-origin got `Authorization: Bearer <CRED>`, **no** `X-ADC-Gateway-Token`, `user-agent: curl/8.23.0`, SNI `echo-origin…`. |
| c2 | `jq -nc '{…}' \| curl -X POST -H 'Content-Type: application/json' -H <placeholder> --data-binary @-` | 200; body arrived byte for byte (`{"title":"sp21","n":2}\n`). |
| c3 | curl **without** the header | `401`, body `authentication failed` (agentgateway), no origin record. |
| c4 | curl `-f` | 401 → `curl: (22) The requested URL returned error: 401`, exit 22 (without `-f` curl exits 0 on 401). |
| w | What survives between turns? | **Same `contextId`, next turn: `/data/workspace` kept; `/tmp` and `/home/kagent` gone.** New context: all three empty. (`/tmp` and `/data` are tmpfs in the gVisor actor.) |
| g1 | 06 §5.2 template, `/tmp/repos/sp21-repo` (Helm default `cloneRoot`) | clone branch, exit 0, HEAD = server commit, `cat`/`jq` on cloned files ok. Server: `GET info/refs?service=git-upload-pack`, `POST git-upload-pack`, all `auth=ok gwtoken=absent`. |
| g2 | Same template, next turn, same context, `/tmp/repos` | **clone branch again** (the clone is gone, see w); full re-clone, exit 0. |
| g1w/g2w | Same with `/data/workspace/repos/sp21-repo` | g1w clone ok; g2w **fetch branch**: `fetch`, `remote set-head --auto` (`'origin/HEAD' is unchanged…`), `checkout --detach origin/HEAD` exit 0, using the `http.extraHeader` stored by the clone branch (2 × `GET info/refs`, `auth=ok`). |
| g4 | `git -c http.extraHeader="X-ADC-Gateway-Token: kagent-credential-injected" ls-remote <CloneURL>` | `HEAD` + `refs/heads/main` = server commit. |
| g5 | `git ls-remote` **without** the header | Gateway 401 → git: `fatal: could not read Username for 'http://sp21-egress…:8080': No such device or address`, exit 128; no request at the git server. |
| g6 | commit + `git push origin HEAD:refs/heads/sp21-<run>` through the derived route | push ok (`* [new branch]`); server: `info/refs?service=git-receive-pack` + `POST git-receive-pack`, `auth=ok gwtoken=absent`; branch exists on the server with the agent's commit. |
| g6i | `git commit` without identity | **fails**: `Author identity unknown *** Please tell me who you are.` (no global git identity in the image; `~/.gitconfig` absent). |
| v1 | Secrets visible to the agent? | `.git/config` holds only `extraHeader = X-ADC-Gateway-Token: kagent-credential-injected`; no global gitconfig; env names matching token/cred/key: only `ANTHROPIC_API_KEY` (= kagent placeholder, SP-02). Neither `<CRED>` nor the gateway token in any output. |

Evidence: trimmed output of `./run.sh` (2026-12-12), verdict lines:

```
Agent sp21-a: Accepted=True EgressPoliciesApplied=True ResolvedRefs=True Compatible=True Ready=True workloadImage=10.96.200.10:5000/adc-harness@sha256:7582838a5ff5ac511e320844e9d66f40d7eb24658c98e4022c505454e7c27338
PASS u1: agent shell runs as uid=65532(kagent) gid=65532(kagent); HOME=/home/kagent; PWD=/data/workspace
OBSERVED u1w: writable: /home/kagent writable,/tmp writable,/data/workspace writable
OBSERVED u2: apk add at runtime: TASK_STATE_COMPLETED | ERROR: Unable to open log: Permission denied exit=0
PASS t1: curl, jq, git on PATH: curl=/usr/bin/curl jq=/usr/bin/jq git=/usr/bin/git wget=/usr/bin/wget python3=absent openssl=absent
PASS c1: curl GET + jq: agent printed origin's request_id 9564de4a-ec95-4c9d-9fb9-09e13d4eb655; origin got Authorization: Bearer <CRED>, no X-ADC-Gateway-Token, ua curl/8.23.0
PASS c2: jq-built JSON body POSTed with curl -> 200; origin body: "{\"title\":\"sp21\",\"n\":2}\n"
PASS c3: curl without header -> http=401, no origin record; body: authentication failed
OBSERVED c4: curl -f: ok curl: (22) The requested URL returned error: 401 curl-exit=22 exit=0
OBSERVED w: files after the turn, same context: /tmp=gone /data/workspace=kept /home/kagent=gone ; new context: /tmp=gone /data/workspace=gone /home/kagent=gone ; mounts: on /tmp type tmpfs,on /data type tmpfs,
PASS g1: 06 §5.2 template, cloneRoot /tmp/repos: clone branch, HEAD 525ae0ece069, jq on a cloned file ok; server: GET /repo.git/info/refs?git-upload-pack,POST /repo.git/git-upload-pack, all auth=ok gwtoken=absent
OBSERVED g2: same template next turn (same context), /tmp/repos: branch=clone (exit tpl-exit=0; server: GET /repo.git/info/refs?git-upload-pack,POST /repo.git/git-upload-pack)
PASS g1w: template, dir /data/workspace/repos: clone branch ok; server: GET /repo.git/info/refs?git-upload-pack,POST /repo.git/git-upload-pack
PASS g2w: next turn same context, /data/workspace/repos: fetch branch (stored http.extraHeader) exit 0; server: GET /repo.git/info/refs?git-upload-pack,GET /repo.git/info/refs?git-upload-pack
PASS g4: ls-remote with http.extraHeader: 525ae0ece069b83701c987c3efd284eacbdeb24e HEAD 525ae0ece069b83701c987c3efd284eacbdeb24e refs/heads/main
PASS g5: ls-remote without header -> no request at the git server; git says: fatal: could not read Username for 'http://sp21-egress.spike-sp21.svc.cluster.local:8080': No such device or address exit=128
PASS g6: push through the derived route: server branch sp21-e796a4 = 'sp21-agent sp21 push e796a4'; receive-pack requests auth=ok
OBSERVED g6i: commit without identity: commit-no-identity-exit=failed Author identity unknown  *** Please tell me who you are.
PASS v1: neither credential nor gateway token in .git/config, git global config or env (extraHeader stores only the placeholder: extraHeader = X-ADC-Gateway-Token: kagent-credential-injected)
```

Example origin record (c1) and git server log (g6):

```
{"sni":"echo-origin.adc-stubs.svc.cluster.local","method":"GET","target":"/sp21-api/sp21-c1-…/items/1","headers":[["accept","*/*"],["user-agent","curl/8.23.0"],["authorization","Bearer <CRED>"],["host","echo-origin.adc-stubs.svc.cluster.local"]],"request_id":"9564de4a-…"}
sp21-git: GET /repo.git/info/refs?service=git-receive-pack ua=git/2.54.1 auth=ok gwtoken=absent
sp21-git: POST /repo.git/git-receive-pack? ua=git/2.54.1 auth=ok gwtoken=absent
```

## Conclusion

* **V-28 confirmed:** the project's image (golang-adk of kagent 1.1.0-beta1 + `curl git jq`,
  digest-pinned in `Harness.spec.workload.image`, pulled by atelet from a registry) is accepted by
  kagent 1.1.0-beta1 / Substrate 1.1.0-rc.1; the Agent becomes Ready and its `bash` tool runs as
  **UID/GID 65532** inside the gVisor actor with `curl`, `jq`, `git` on `PATH`. Runtime package
  installs fail (non-root), so the image is the only way to add tools (06 §5.2.1 holds).
* **06 §5.2 `connections` text works as written** with curl: placeholder header → token injected
  by Substrate, checked and stripped by the Gateway, credential added; without the header a
  deterministic 401 `authentication failed`. jq works for parsing responses and building bodies.
* **06 §5.2 git template works as written** (clone, `http.extraHeader` stored in the clone so
  later `fetch` and `push` carry the placeholder, push through the derived route), **but the
  Helm default `cloneRoot: /tmp/repos` defeats its fetch branch**: `/tmp` (and `$HOME`) are
  wiped after every turn, only `/data/workspace` survives between turns of the same context
  (nothing survives into a new context). With `/tmp/repos` every turn re-clones; with a
  directory under `/data/workspace` the fetch branch runs.
* Git without the header fails with a misleading message (`could not read Username …`), not "401".
* `git commit` fails without an identity; nothing in the image or the template sets one.

## What the 06 §5.2 prompt lines need to say

* `connections` section: keep "Send the header `X-ADC-Gateway-Token: kagent-credential-injected`
  on every request" and "Use curl for HTTP requests (jq is available for JSON)" — both true for
  this image. Worth adding (facts from this spike + SP-02): use the base URL exactly as listed;
  a `401` with body `authentication failed` means the header was missing; prefer `curl -sS -f`
  (or `-w '%{http_code}'`) so HTTP errors are visible (curl exits 0 on 4xx otherwise); no
  `python3`/`openssl` in the image; packages cannot be installed.
* `git.<c>` template: the template text itself is fine (works verbatim). Needs:
  (1) `.Directory` under the persistent working directory — **Helm default
  `gitRepositories.cloneRoot` should be `/data/workspace/repos` (or a relative `repos`, the cwd
  is `/data/workspace`), not `/tmp/repos`**; (2) a line telling the agent to set a commit
  identity if it commits, e.g. `git -C {{.Directory}} config user.name "<worker>"` /
  `user.email` (or the template sets it after clone — owner decision what identity); (3) a hint
  that `could not read Username` means the `http.extraHeader` placeholder was not sent (run git
  inside the clone, or pass `-c http.extraHeader=…`).

## Can now be written

* **06 V-28**: verified (SP-21): image accepted, UID 65532, tools present; 06 §5.2.1 Dockerfile
  shape confirmed (`apk add` of `curl jq` — `git` already in base). **06 §5.2.1** add: the harness
  image must be served from a registry atelet can pull (digest ref; `kind load` is not enough;
  plain HTTP only for RFC 1918/loopback hosts — adc-zmy README); `/tmp` and `$HOME` are per-turn
  tmpfs, `/data/workspace` persists per context.
* **06 §5.2 / Helm `gitRepositories.cloneRoot` (00 §20.9, 06 line ~1331)**: default should be
  under `/data/workspace` (see above) — owner decision, since 00 §20.9 names `/tmp/repos`.
* **07 IT-HIMG-01/02** (T0 structure test): expected values confirmed — `curl`/`jq`/`git` exit 0
  as 65532; user `65532:65532`, entrypoint `/app`, `HOME=/home/kagent` (from base).
* **07 IT-HIMG-03** (T3): expected result as observed in c1/g1/g4/g6: echo-origin record with the
  injected credential and no `X-ADC-Gateway-Token`; git server requests `info/refs` + `git-upload-pack`
  (+ `git-receive-pack` on push) with the credential; outputs returned to stub-llm. Note for the
  test: stub-llm `#script:sh` takes one line — multi-line templates need base64 or `;`; the
  directive is `#script:sh`, not `#script:shell`.
* **07 IT-HIMG-04** (T2): expected result "Harness accepted, Agent Ready, `status.workloadImage`
  = pinned ref" is what was observed for the matching release; the mismatch case was not run.
* **07 IT-PRS-10**: "curl, jq and git are available" is true; no python3/openssl.
* **09 SP-21 / R-23**: resolved for kagent 1.1.0-beta1; R-23 (rebuild per release) stands.

## Still open

* Mismatched kagent/ADK image version (IT-HIMG-04 negative case) — not tested.
* Whether a real model follows the 06 §5.2 lines (only stub-llm used here; no real-LLM call).
* `/data/workspace` lifetime across Substrate snapshot/restore and idle eviction of a context —
  only "next turn, same context" observed.
* Git origin over HTTPS through the derived route (here plain HTTP origin; HTTPS shown on echo).
* Commit identity: which name/email the template should set (owner).
