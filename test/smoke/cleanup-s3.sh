#!/usr/bin/env bash
# Removes the S3 fixture (fixture.bash) from the console and the harness namespace adc-smoke-s3
# (bead adc-80w.1). Run by hand, not a check (test/smoke/README.md "Slice 3"):
#   test/smoke/cleanup-s3.sh <context>     (the console must use the smoke overlay: mock-oidc)
# In-use rule (00 §20.3): an object holding a relationship is in use, so the Worker drops its
# Models and Endpoints and goes first, an Endpoint holding a Credential becomes open
# and the Model's key a secretRef before they are deleted, the Credentials last.
set -euo pipefail
CTX="${1:?usage: cleanup.sh <context>}"
case "$CTX" in kind-agent-dev-console-?*) ;; *) echo "refusing context $CTX (AGENTS.md host rules)" >&2; exit 2 ;; esac
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
export SMOKE_CONTEXT="$CTX" NAMESPACE="${NAMESPACE:-adc-system}"
. "$HERE/lib.sh"
. "$HERE/console.bash"
. "$HERE/s3/fixture.bash"
login alice

del() { # <plural> <name>
  BASE='' api alice GET "/api/v1/$1/$2"
  [ "$API_STATUS" = 404 ] && return 0
  head_commit alice
  api alice DELETE "/api/v1/$1/$2"
  expect_status 200 "delete $1/$2" || { echo "$API_BODY" >&2; return 1; }
}
put_spec() { # <plural> <name> <jq filter on .spec>
  BASE='' api alice GET "/api/v1/$1/$2"
  [ "$API_STATUS" = 200 ] || return 0
  local cur="$API_BODY"
  head_commit alice
  api alice PUT "/api/v1/$1/$2" "$(jq -c --arg n "$2" "{metadata: {name: \$n}, spec: (.spec | $3)}" <<<"$cur")"
  expect_status 200 "edit $1/$2" || { echo "$API_BODY" >&2; return 1; }
}

put_spec workers "$S3_WORKER" '.endpointRefs = [] | .modelRefs = [] | del(.connectionRefs, .gitRepositoryRefs)'
del workers "$S3_WORKER"
for e in s3-bearer s3-bearer2 s3-hook s3-hook2; do
  put_spec endpoints "$e" 'del(.credentialRef, .secretRef, .webhook) | .type = "open"'
done
for e in s3-open s3-bearer s3-bearer2 s3-hook s3-hook2; do del endpoints "$e"; done
put_spec models "$S3_MODEL" 'del(.credentialRef) | .secretRef = {name: "s3-unused", key: "key"}'
del models "$S3_MODEL"
for c in s3-llm-key s3-bearer-tok s3-bearer2-tok s3-hook-sec s3-hook2-sec; do del credentials "$c"; done
k delete namespace "$S3_NS" --ignore-not-found --wait=false >/dev/null
echo "S3 fixture removed"
