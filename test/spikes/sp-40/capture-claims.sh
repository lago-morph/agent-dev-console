#!/usr/bin/env bash
# SP-40: record the claim NAMES and SHAPES (never values) that Vault receives from
# "Sign in with Cloudflare" when the owner logs in to Vault through auth/oidc role "owner".
#
# Why a live stream and not `kubectl logs`: role owner has verbose_oidc_logging=true, but
# vault-plugin-auth-jwt writes those lines at DEBUG level ("OIDC provider response", path_oidc.go)
# and this Vault server logs at INFO, so they never reach the pod log. `vault monitor
# -log-level=debug` streams debug lines to this one client without changing the server's log level
# (nothing shared is reconfigured). So: START THIS FIRST, then the owner signs in.
#
# Nothing with a value is written anywhere: the stream goes through a FIFO in a private temp dir
# into jq, which keeps names and shape classes only. Output: claims-cloudflare.txt (next to this
# script) and stdout. Exits after the first claims line, or after SP40_WAIT seconds (default 1200).
#
#   test/spikes/sp-40/capture-claims.sh            # wait for the owner's login
#   test/spikes/sp-40/capture-claims.sh --selftest # run the redaction filter on a synthetic line
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
# Other cluster or role (e.g. cloud-sandbox.sh): SP40_KUBE_CONTEXT, VAULT_KEYS_FILE, SP40_ROLE (only
# named in the output's header), SP40_OUT.
# SP40_RAW_FILE (unset by default: then nothing with a value is written anywhere): also appends the
# raw "OIDC provider response" lines, WITH VALUES, to that file (mode 600; keep it out of git and
# delete it after use). For a login that cannot be repeated if the filter below misreads a line.
OUT="${SP40_OUT:-$here/claims-cloudflare.txt}"
K=(kubectl --context "${SP40_KUBE_CONTEXT:-kind-agent-dev-console-dev}")
ROLE="${SP40_ROLE:-owner}"
KEYS="${VAULT_KEYS_FILE:-$HOME/.secrets/agent-dev-console/vault}"
WAIT="${SP40_WAIT:-1200}"

# jq: shape class of a value. Strings are classified by pattern only; no character of a value is
# ever emitted (array lengths and object keys are).
read -r -d '' JQ_SHAPE <<'EOF' || true
def cls:
  if type == "string" then
    (if test("^[0-9a-f]{32}$") then "string(hex32)"
     elif test("^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$") then "string(uuid)"
     elif test("^[^@\\s]+@[^@\\s]+$") then "string(email-like)"
     elif test("^https?://") then "string(url)"
     elif test("^[0-9]+$") then "string(digits)"
     elif . == "" then "string(empty)"
     else "string" end)
  elif type == "array" then "array[\(length)] of \(map(cls) | unique | join("|"))"
  elif type == "object" then "object{" + (to_entries | map("\(.key): \(.value | cls)") | join(", ")) + "}"
  else type end;
def b64url: gsub("-"; "+") | gsub("_"; "/") | . + ("=" * ((4 - (length % 4)) % 4)) | @base64d;
EOF

# Reads Vault's JSON log lines; remembers the ID-token claim names from the "id_token" line, and on
# the "claims" line (ID token merged with /userinfo) prints name, source and shape. Returns 0 then.
summarise() {
  local idnames="[]" line kind
  while IFS= read -r line; do
    case "$line" in *"OIDC provider response"*)
      [ -z "${SP40_RAW_FILE:-}" ] || (umask 077; printf '%s\n' "$line" >>"$SP40_RAW_FILE") ;;
    esac
    kind="$(jq -r 'select(."@message" == "OIDC provider response")
                   | if has("id_token") then "id" elif has("claims") then "claims" else empty end' \
            <<<"$line" 2>/dev/null || true)"
    case "$kind" in
      id) idnames="$(jq -c "$JQ_SHAPE"'
             .id_token | split(".")[1] | b64url | fromjson | keys' <<<"$line" 2>/dev/null)" ;;
      claims)
        jq -r --argjson idn "$idnames" --arg role "$ROLE" "$JQ_SHAPE"'
          ."@timestamp" as $t | .claims | fromjson
          | "# SP-40 claims Vault received from Sign in with Cloudflare (role \($role)), \($t)",
            "# names and shape classes only; source: id_token = in the ID token, userinfo = only from /userinfo",
            (to_entries[] | .key as $k | "\($k)\t\(if ($idn | any(.[]; . == $k)) then "id_token" else "userinfo" end)\t\(.value | cls)")' \
          <<<"$line" 2>/dev/null   # a jq parse error would quote the input, values included
        return 0 ;;
    esac
  done
  return 1
}

if [ "${1:-}" = "--selftest" ]; then
  # Synthetic, made-up line in Vault's JSON log format: shows what the output looks like.
  hdr="$(printf '{"alg":"RS256"}' | base64 -w0 | tr '+/' '-_' | tr -d '=')"
  pl="$(printf '{"iss":"https://issuer.example","sub":"0123456789abcdef0123456789abcdef","aud":["c"],"exp":1,"iat":1}' \
        | base64 -w0 | tr '+/' '-_' | tr -d '=')"
  {
    jq -nc --arg t "$hdr.$pl.xxxxxxxxxxx" '{"@message":"OIDC provider response","id_token":$t}'
    jq -nc '{"@message":"OIDC provider response","@timestamp":"selftest",
             claims:({iss:"https://issuer.example",sub:"0123456789abcdef0123456789abcdef",aud:["c"],
                      exp:1,iat:1,email:"someone@example.com",email_verified:true,groups:["a","b"]}|tojson)}'
  } | summarise
  exit
fi

[ -s "$KEYS" ] || { echo "missing $KEYS" >&2; exit 2; }
tmp="$(mktemp -d)"; chmod 700 "$tmp"; mkfifo "$tmp/log"
trap 'kill "$mon" 2>/dev/null || true; rm -rf "$tmp"' EXIT
jq -r .root_token "$KEYS" | timeout "$WAIT" "${K[@]}" -n vault exec -i vault-0 -- \
  sh -c 'read -r VAULT_TOKEN; export VAULT_TOKEN; exec vault monitor -log-level=debug -log-format=json' \
  >"$tmp/log" 2>/dev/null &
mon=$!
echo "listening on Vault's debug stream for up to ${WAIT}s; the owner can sign in now" >&2
if summarise <"$tmp/log" | tee "$OUT.partial" && [ -s "$OUT.partial" ]; then
  mv "$OUT.partial" "$OUT"
  echo "written: $OUT" >&2
else
  rm -f "$OUT.partial"
  echo "no 'OIDC provider response' claims line seen within ${WAIT}s" >&2
  exit 1
fi
