# shellcheck shell=bash disable=SC2034
# Console API client of the slice smoke checks (bead adc-cy3.2). Sourced by a check after
# "$SMOKE_LIB": . "$(dirname "$0")/../console.bash"
# Needs curl, jq and base64. Every request goes to the console's external URL (the hostname of
# HTTPRoute adc-console in $NAMESPACE, i.e. through the tunnel, as a browser would).
#
# Logins use the test IdP mock-oidc (test/stubs/mock-oidc; the install points auth.oidc at it,
# test/smoke/s1/values-smoke.yaml). The identities are those of docs/08 §3.2:
#   alice  sub-alice  groups [adc-admins]  admin (group)
#   bob    sub-bob    no groups            user
#   carol  sub-carol  groups [adc-ops]     user
#   dave   sub-dave   no groups            admin (subject list, auth.adminSubjects)

# console_url: https://<hostname of HTTPRoute adc-console>, without a trailing slash.
console_url() {
  local host
  host="$(k -n "$NAMESPACE" get httproute adc-console -o jsonpath='{.spec.hostnames[0]}')"
  [ -n "$host" ] || { echo "no hostname on HTTPRoute $NAMESPACE/adc-console" >&2; return 1; }
  printf 'https://%s\n' "$host"
}

CONSOLE_URL="${CONSOLE_URL:-$(console_url)}"
# One cookie jar per identity, in a directory removed when the check ends.
SMOKE_JARS="$(mktemp -d)"
trap 'rm -rf "$SMOKE_JARS"' EXIT

_b64url() { base64 -w0 | tr '+/' '-_' | tr -d '='; }

_identity_claims() { # <name> -> JSON claims (without nonce and aud)
  case "$1" in
    alice) echo '{"sub":"sub-alice","name":"alice","groups":["adc-admins"]}' ;;
    bob) echo '{"sub":"sub-bob","name":"bob"}' ;;
    carol) echo '{"sub":"sub-carol","name":"carol","groups":["adc-ops"]}' ;;
    dave) echo '{"sub":"sub-dave","name":"dave"}' ;;
    *) echo "unknown identity $1" >&2; return 1 ;;
  esac
}

# login <name>: signs <name> in (GET /auth/login, then /auth/callback with a code of mock-oidc
# for that identity); the session cookie is kept in the jar of <name>.
login() {
  local name="$1" jar="$SMOKE_JARS/$1" loc query nonce state client claims code status
  : >"$jar"
  loc="$(curl -sS -o /dev/null -c "$jar" -b "$jar" -w '%{redirect_url}' "$CONSOLE_URL/auth/login?returnTo=/")"
  query="${loc#*\?}"
  _param() { tr '&' '\n' <<<"$query" | sed -n "s/^$1=//p" | head -1 | sed 's/%\([0-9A-Fa-f][0-9A-Fa-f]\)/\\x\1/g' | xargs -0 printf '%b'; }
  nonce="$(_param nonce)"; state="$(_param state)"; client="$(_param client_id)"
  [ -n "$state" ] || { echo "login $name: /auth/login did not redirect to the IdP (got '$loc')" >&2; return 1; }
  claims="$(_identity_claims "$name")"
  code="$(jq -c --arg n "$nonce" --arg a "$client" '. + {nonce: $n, aud: $a}' <<<"$claims" | _b64url)"
  status="$(curl -sS -o /dev/null -c "$jar" -b "$jar" -w '%{http_code}' \
    "$CONSOLE_URL/auth/callback?code=$code&state=$state")"
  [ "$status" = 302 ] || { echo "login $name: /auth/callback answered $status, want 302" >&2; return 1; }
}

# api <name|-> <METHOD> <path> [<json body>]: one API request as <name> ("-": no login).
# With BASE set, sends it as X-ADC-Base-Commit (every write needs it, docs/04 §4.3.1); with
# API_HEADER set (one "Name: value"), sends that header too (e.g. X-ADC-Act-As: user).
# Sets API_STATUS (the HTTP status), API_BODY (the response body) and API_COMMIT (the
# X-ADC-Commit response header, or empty); prints nothing and does not fail on any status.
# Call it directly, not in $(...), or the variables are lost.
api() {
  local name="$1" method="$2" path="$3" body="${4:-}" args=()
  [ "$name" = - ] || args+=(-b "$SMOKE_JARS/$name")
  [ -z "${BASE:-}" ] || args+=(-H "X-ADC-Base-Commit: $BASE")
  [ -z "${API_HEADER:-}" ] || args+=(-H "$API_HEADER")
  [ -z "$body" ] || args+=(-H 'Content-Type: application/json' --data-binary "$body")
  API_STATUS="$(curl -sS -o "$SMOKE_JARS/.body" -D "$SMOKE_JARS/.headers" -w '%{http_code}' \
    -X "$method" "${args[@]}" "$CONSOLE_URL$path")"
  API_BODY="$(cat "$SMOKE_JARS/.body")"
  API_COMMIT="$(tr -d '\r' <"$SMOKE_JARS/.headers" | sed -n 's/^[Xx]-[Aa][Dd][Cc]-[Cc]ommit: *//p' | tail -1)"
}

# head_commit <name>: sets BASE to the console's current commit (X-ADC-Commit of a list).
head_commit() {
  BASE='' api "$1" GET /api/v1/prompts
  expect_status 200 "GET /api/v1/prompts as $1"
  BASE="$API_COMMIT"
  [ -n "$BASE" ] || { echo "no X-ADC-Commit on GET /api/v1/prompts" >&2; return 1; }
}

# expect_status <want> <what>: fails the check (prints got and want) unless API_STATUS is <want>.
expect_status() {
  if [ "$API_STATUS" != "$1" ]; then
    echo "$2: got HTTP $API_STATUS, want $1" >&2
    return 1
  fi
}

# ---- GitOps repo and ArgoCD -----------------------------------------------------------------

# gitops_sync: a clone of $GITOPS_REPO in the check's temporary directory, fetched up to date;
# prints its path. Uses the caller's git credentials, like the canary check.
gitops_sync() {
  local dir="$SMOKE_JARS/gitops"
  if [ ! -d "$dir/.git" ]; then
    git clone --quiet -- "$GITOPS_REPO" "$dir" >&2
  else
    git -C "$dir" fetch --quiet origin >&2
  fi
  printf '%s\n' "$dir"
}

# commit_check <commit> <base> <sub>: <commit> is the only commit after <base> on the
# console's branch and its message names <sub> (AC-GITOPS-01).
commit_check() {
  local dir n msg
  dir="$(gitops_sync)"
  n="$(git -C "$dir" rev-list --count "$2..$1")"
  [ "$n" = 1 ] || { echo "commit $1: $n commits after $2, want 1" >&2; return 1; }
  msg="$(git -C "$dir" log -1 --format=%B "$1")"
  grep -qF "$3" <<<"$msg" || { echo "commit $1: message does not name $3: $msg" >&2; return 1; }
}

# ARGO_APP: the console's ArgoCD Application (charts/adc templates/argocd.yaml).
ARGO_APP="${ARGO_APP:-adc-objects}"
ARGO_NS="${ARGO_NS:-argocd}"

_argo_at() { # <commit>: the Application is Synced at <commit> or later and its last sync succeeded
  local rev st phase
  rev="$(k -n "$ARGO_NS" get application "$ARGO_APP" -o jsonpath='{.status.sync.revision}')"
  st="$(k -n "$ARGO_NS" get application "$ARGO_APP" -o jsonpath='{.status.sync.status}')"
  phase="$(k -n "$ARGO_NS" get application "$ARGO_APP" -o jsonpath='{.status.operationState.phase}')"
  [ "$st" = Synced ] && [ "$phase" = Succeeded ] || return 1
  [ "$rev" = "$1" ] && return 0
  git -C "$SMOKE_JARS/gitops" merge-base --is-ancestor "$1" "$rev" 2>/dev/null
}

# wait_synced <commit>: asks ArgoCD to refresh (instead of waiting for its 3-minute poll) and
# waits up to 240 s until the Application is Synced at <commit> or a later one.
wait_synced() {
  gitops_sync >/dev/null
  k -n "$ARGO_NS" annotate application "$ARGO_APP" argocd.argoproj.io/refresh=normal --overwrite >/dev/null
  wait_until 240 _argo_at "$1" || {
    echo "ArgoCD $ARGO_APP not Synced at $1: $(k -n "$ARGO_NS" get application "$ARGO_APP" -o jsonpath='{.status.sync.status} {.status.sync.revision} {.status.operationState.message}')" >&2
    return 1
  }
}

# yaml_json: YAML on stdin as JSON (kubectl's client-side conversion; no server call).
yaml_json() { k create --dry-run=client -o json -f -; }

# smoke_suffix: a short suffix that makes the names of one run unique.
smoke_suffix() { printf '%s%04x' "$(date +%H%M%S)" "$((RANDOM % 65536))"; }
