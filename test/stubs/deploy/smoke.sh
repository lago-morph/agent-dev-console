#!/usr/bin/env bash
# Smoke test of the four MVP stubs in adc-stubs on the given kube context: every Deployment
# Available, then requests sent from the a2a-caller / hook-sender pods and checked against the
# stubs' recordings.   ./smoke.sh <context>
# Prints PASS/FAIL per check; exit code = number of failures.
DEPLOY_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=lib.sh
. "$DEPLOY_DIR/lib.sh"
set +e
FAILS=0
pass() { printf 'PASS %s\n' "$*"; }
fail() { printf 'FAIL %s\n' "$*"; FAILS=$((FAILS + 1)); }
check() { local name="$1"; shift; if "$@"; then pass "$name"; else fail "$name"; fi; }
# shellcheck disable=SC2329  # called through check
jqe() { jq -e "$@" >/dev/null; }   # reads stdin
caller() { k -n "$NS" exec deploy/a2a-caller -- "$@"; }
# admin port, from inside adc-stubs; only records newer than this run's baseline (records are shared)
declare -A BASE
records() { caller curl -s "http://$1.$NS.svc:9090/_requests?since=${BASE[$1]:-0}"; }
nonce="$(od -An -N6 -tx1 /dev/urandom | tr -d ' \n')"

# 1. Deployments
# shellcheck disable=SC2329  # called through check
available() { k -n "$NS" wait --for=condition=Available "deploy/$1" --timeout=120s >/dev/null; }
for d in echo-origin stub-llm a2a-caller hook-sender; do
  check "deploy/$d Available" available "$d"
done
# Records are shared with whatever else uses the stubs: never DELETE them; read only those after
# this baseline.
for s in echo-origin stub-llm; do
  BASE[$s]="$(caller curl -s "http://$s.$NS.svc:9090/_requests" | jq '[.requests[].seq] | max // 0')"
done

# 2. echo-origin over HTTP: raw target byte for byte, header recorded, nothing reflected
tgt="/smoke/x/%2F//y?b=2&a=1&c=%20&d"
out="$(caller a2a-caller --http-method GET --no-body -H "X-Smoke: $nonce" "http://echo-origin.$NS.svc$tgt")"
# shellcheck disable=SC2016  # the single-quoted scripts below are run by bash -c / jq, not expanded here
check "echo-origin http: 200 ok, request not reflected" \
  bash -c '[ "$(jq -r "select(.event==\"end\") | \"\(.status) \(.json.ok)\"" <<<"$1")" = "200 true" ] && ! grep -q "$2" <<<"$(jq -c "select(.event==\"end\")" <<<"$1")"' _ "$out" "$nonce"
rec="$(records echo-origin)"
# shellcheck disable=SC2016
check "echo-origin http: recorded raw target, query and header" \
  bash -c 'jq -e --arg t "$2" --arg n "$3" ".requests | map(select(.target==\$t and .path==\"/smoke/x/%2F//y\" and .query==\"b=2&a=1&c=%20&d\" and (.headers|any(.[0]==\"X-Smoke\" and .[1]==\$n)))) | length==1" <<<"$1" >/dev/null' _ "$rec" "$tgt" "$nonce"

# 2b. echo-origin: Authorization and traceparent recorded as sent; body hash, length, first 4 KiB
big="$(head -c 5000 /dev/zero | tr '\0' x)"
out="$(caller a2a-caller -H "Authorization: Bearer smoke-$nonce" --data "$big" "http://echo-origin.$NS.svc/smoke/body/$nonce")"
tp="$(jq -r 'select(.event=="request") | .headers[] | select(.[0]=="traceparent") | .[1]' <<<"$out")"
sha="$(printf %s "$big" | sha256sum | cut -d' ' -f1)"
# shellcheck disable=SC2329  # called through check
echo_rec() {
  records echo-origin | jq -e --arg t "/smoke/body/$nonce" --arg a "Bearer smoke-$nonce" --arg tp "$tp" --arg sha "$sha" '
    [.requests[] | select(.target==$t)] | length==1 and (.[0]
      | (.headers|any(.[0]=="Authorization" and .[1]==$a)) and (.headers|any(.[0]=="traceparent" and .[1]==$tp))
        and ($tp|test("^00-[0-9a-f]{32}-[0-9a-f]{16}-01$")) and (.time|test("^20"))
        and .body_len==5000 and .body_sha256==$sha and (.body|length)==4096 and .body_truncated)' >/dev/null
}
check "echo-origin: recorded Authorization and traceparent as sent, body sha256 and first 4096 of 5000 bytes" echo_rec

# 3. echo-origin over HTTPS on its three hostnames, verified against the private CA
if k -n "$NS" get secret echo-origin-tls >/dev/null 2>&1; then
  ip="$(k -n "$NS" get svc echo-origin -o jsonpath='{.spec.clusterIP}')"
  for _ in $(seq 1 30); do caller test -s /etc/adc-ca/ca.crt && break; sleep 5; done   # kubelet syncs the optional Secret
  for h in echo-a.test echo-b.test echo-c.test; do
    out="$(caller a2a-caller --http-method GET --no-body --cacert /etc/adc-ca/ca.crt --resolve "$h:443:$ip" "https://$h/tls-smoke?n=$nonce")"
    # shellcheck disable=SC2016
    check "echo-origin https: $h 200 with verified certificate (CA adc-private-ca)" \
      bash -c '[ "$(jq -r "select(.event==\"end\") | .status" <<<"$1")" = 200 ]' _ "$out"
    # shellcheck disable=SC2016
    check "echo-origin https: recorded tls=true, sni=$h" \
      bash -c 'jq -e --arg q "n=$2" --arg h "$3" "[.requests[] | select(.query==\$q and .tls and .sni==\$h)] | length==1" <<<"$1" >/dev/null' _ "$(records echo-origin)" "$nonce" "$h"
  done
else
  fail "echo-origin https: Secret echo-origin-tls missing (ClusterIssuer adc-private-ca)"
fi

# 4. stub-llm: Anthropic Messages, non-streaming and streaming
body='{"model":"stub","max_tokens":16,"temperature":0.1,"system":"SMOKE-SYS-'"$nonce"'","messages":[{"role":"user","content":"#script:answer smoke-'"$nonce"'"}]}'
out="$(caller a2a-caller --no-a2a-version -H 'x-api-key: smoke-key' -H 'anthropic-version: 2023-06-01' --data "$body" "http://stub-llm.$NS.svc:8080/v1/messages")"
# shellcheck disable=SC2016
check "stub-llm: scripted answer" \
  bash -c '[ "$(jq -r "select(.event==\"end\") | .json.content[0].text" <<<"$1")" = "smoke-$2" ]' _ "$out" "$nonce"
body='{"model":"stub","max_tokens":16,"stream":true,"messages":[{"role":"user","content":"#script:stream 3 400"}]}'
out="$(caller a2a-caller --no-a2a-version -H 'x-api-key: smoke-key' --data "$body" "http://stub-llm.$NS.svc:8080/v1/messages")"
# shellcheck disable=SC2016
check "stub-llm: SSE stream, 3 text deltas >= 300 ms apart" \
  bash -c 'jq -s -e "[.[] | select(.event==\"sse\" and .json.type==\"content_block_delta\") | .t_ms] | length==3 and (.[1]-.[0])>=300 and (.[2]-.[1])>=300" <<<"$1" >/dev/null' _ "$out"
# shellcheck disable=SC2016
check "stub-llm: recorded body members, system prompt, x-api-key only as hash" \
  bash -c 'jq -e --arg s "SMOKE-SYS-$2" "[.requests[] | select(.llm.system==\$s)] | length==1 and (.[0] | .llm.members==[\"max_tokens\",\"messages\",\"model\",\"system\",\"temperature\"] and (.headers|any(.[0]==\"x-api-key\" and (.[1]|startswith(\"redacted:sha256=\")))))" <<<"$1" >/dev/null' _ "$(records stub-llm)" "$nonce"

# 4a. stub-llm over HTTPS (a Model's baseUrl is https://, FR-205), verified against the private CA
if k -n "$NS" get secret stub-llm-tls >/dev/null 2>&1; then
  for _ in $(seq 1 30); do caller test -s /etc/adc-ca/ca.crt && break; sleep 5; done   # kubelet syncs the optional Secret
  body='{"model":"stub","max_tokens":16,"messages":[{"role":"user","content":"#script:answer tls-'"$nonce"'"}]}'
  out="$(caller a2a-caller --no-a2a-version --cacert /etc/adc-ca/ca.crt -H 'x-api-key: smoke-key' --data "$body" "https://stub-llm.$NS.svc:8443/v1/messages")"
  # shellcheck disable=SC2016
  check "stub-llm https: scripted answer with verified certificate (CA adc-private-ca)" \
    bash -c '[ "$(jq -r "select(.event==\"end\") | .json.content[0].text" <<<"$1")" = "tls-$2" ]' _ "$out" "$nonce"
  # shellcheck disable=SC2016
  check "stub-llm https: recorded tls=true on listener https" \
    jqe --arg a "tls-$nonce" '[.requests[] | select(.llm.answer==$a and .tls and .listener=="https")] | length==1' <<<"$(records stub-llm)"
else
  fail "stub-llm https: Secret stub-llm-tls missing (ClusterIssuer adc-private-ca)"
fi

# 4b. stub-llm: what the slice checks read from a record, and the directives they use
llm() { caller a2a-caller --no-a2a-version -H 'x-api-key: smoke-key' --data "$1" "http://stub-llm.$NS.svc:8080/v1/messages"; }
answer() { jq -r 'select(.event=="end") | .json.content[0].text'; }
body='{"model":"stub","max_tokens":16,"top_k":5,"system":"SRC-SYS-'"$nonce"'","messages":[{"role":"user","content":"#script:echo-system"}]}'
out="$(llm "$body")"
check "stub-llm: echo-system answers the system prompt" [ "$(answer <<<"$out")" = "SRC-SYS-$nonce" ]
tp="$(jq -r 'select(.event=="request") | .headers[] | select(.[0]=="traceparent") | .[1]' <<<"$out")"
podip="$(k -n "$NS" get pod -l app.kubernetes.io/name=a2a-caller -o jsonpath='{.items[0].status.podIP}')"
# shellcheck disable=SC2329  # called through check
llm_rec() {
  records stub-llm | jq -e --arg s "SRC-SYS-$nonce" --arg ip "$podip:" --arg tp "$tp" --arg b "$body" '
    [.requests[] | select(.llm.system==$s)] | length==1 and (.[0]
      | (.source|startswith($ip)) and (.headers|any(.[0]=="traceparent" and .[1]==$tp)) and .body==$b
        and (.body|fromjson|.top_k)==5 and .llm.auth=="open")' >/dev/null
}
check "stub-llm: recorded source address (the caller pod), traceparent and the raw JSON body" llm_rec
out="$(llm '{"model":"stub","max_tokens":16,"messages":[{"role":"user","content":"payload-'"$nonce"'\n#script:delay 1\n#script:echo-input"}]}')"
# shellcheck disable=SC2016  # jq programs, not expanded here
check "stub-llm: delay followed by echo-input waits >= 1 s, then answers the full input" \
  jqe --arg n "payload-$nonce" 'select(.event=="end") | .t_ms>=1000 and (.json.content[0].text|startswith($n+"\n"))' <<<"$out"
out="$(llm '{"model":"stub","max_tokens":16,"messages":[{"role":"user","content":"#script:fail"}]}')"
check "stub-llm: fail directive answers HTTP 500" jqe 'select(.event=="end") | .status==500 and .json.error.type=="api_error"' <<<"$out"
tools='[{"name":"read_file","input_schema":{"type":"object","properties":{"path":{"type":"string"}},"required":["path"]}},{"name":"bash","input_schema":{"type":"object","properties":{"command":{"type":"string"}},"required":["command"]}}]'
# shellcheck disable=SC2329  # called through check
tool_turns() { # directive, expected command[, system prompt]: turn 1 is one call of the tool bash, turn 2 answers with the tool result
  local d="$1" want="$2" s="${3-}" o1 o2 id
  o1="$(llm "$(jq -nc --arg d "$d" --arg s "$s" --argjson t "$tools" '{model:"stub",max_tokens:16,tools:$t,messages:[{role:"user",content:$d}]} + (if $s == "" then {} else {system:$s} end)')")"
  jq -e --arg c "$want" 'select(.event=="end") | .json | .stop_reason=="tool_use" and (.content|length)==1
    and (.content[0] | .type=="tool_use" and .name=="bash" and .input=={command:$c})' <<<"$o1" >/dev/null || return 1
  id="$(jq -r 'select(.event=="end") | .json.content[0].id' <<<"$o1")"
  o2="$(llm "$(jq -nc --arg d "$d" --arg id "$id" --arg r "result-$nonce" --argjson t "$tools" --argjson a "$(jq -c 'select(.event=="end") | .json.content' <<<"$o1")" \
    --arg s "$s" '{model:"stub",max_tokens:16,tools:$t,messages:[{role:"user",content:$d},{role:"assistant",content:$a},{role:"user",content:[{type:"tool_result",tool_use_id:$id,content:$r}]}]} + (if $s == "" then {} else {system:$s} end)')")"
  [ "$(answer <<<"$o2")" = "result-$nonce" ]
}
# A Connection's agent-facing base URL (A6, 00 §25; 06 §2.3): host adc-egress-<connection>, path /<origin>.
gw="http://adc-egress-echo-a-items.example.svc.cluster.local:8080/echo"
check "stub-llm: http directive calls the tool bash with one curl (address and headers as given), answers the tool result" \
  tool_turns "#script:http GET $gw /items/42 Accept=application/json" \
  "curl -s -o /dev/null -w '%{http_code}' -X GET -H 'Accept: application/json' $gw/items/42"
check "stub-llm: sh directive calls the tool bash with the command, answers the tool result" \
  tool_turns "#script:sh 'curl -s -H \"X: y\" $gw/items/1 | jq .id'" \
  "sh -c 'curl -s -H \"X: y\" $gw/items/1 | jq .id'; echo \"exit=\$?\""
# The git section as pkg/prompt renders it (06 §5.2 built-in template, Helm defaults; A6 clone URL
# http://adc-egress-<gitrepository>.<ns>.svc.cluster.local:8080/git/<path>), for GitRepository widgets of Worker review.
gdir="/data/adc/repos/widgets"
gsteps="if [ -d $gdir/.git ]; then
  git -C $gdir fetch origin && git -C $gdir remote set-head origin --auto && git -C $gdir checkout --detach origin/HEAD
else
  git clone http://adc-egress-widgets.example.svc.cluster.local:8080/git/acme/widgets.git $gdir
fi
git -C $gdir config user.name \"review\" && git -C $gdir config user.email \"review@noreply.invalid\""
gsys="SYS-$nonce

## Git repository widgets (system-generated)
Before working on this repository, make sure you have an up-to-date clone in $gdir:
  ${gsteps//$'\n'/$'\n  '}

## Available connections (system-generated)"
gend="; rc=\$?; echo \"exit=\$rc head=\$(git -C $gdir rev-parse HEAD 2>/dev/null)\""
check "stub-llm: git clone directive calls the tool bash with the generated clone instructions, answers the tool result" \
  tool_turns "#script:git clone widgets" "{"$'\n'"$gsteps"$'\n'"}$gend" "$gsys"
check "stub-llm: git push directive runs the clone instructions, then pushes HEAD to the branch" \
  tool_turns "#script:git push widgets at-$nonce-1" "{"$'\n'"$gsteps"$'\n'"} && git -C $gdir push origin HEAD:refs/heads/at-$nonce-1$gend" "$gsys"

# 4c. a2a-caller: the A2A 1.0 request forms as echo-origin receives them
a2a() { caller env "SMOKE_TOKEN=tok-$nonce" a2a-caller --bearer-env SMOKE_TOKEN "$@"; }
out="$(a2a -t "m-$nonce" -H 'X-User-Id: forged' "http://echo-origin.$NS.svc/a2a/send/$nonce"
       a2a -t "m-$nonce" --return-immediately "http://echo-origin.$NS.svc/a2a/async/$nonce"
       a2a -t "m-$nonce" -m SendStreamingMessage "http://echo-origin.$NS.svc/a2a/stream/$nonce"
       a2a -m GetTask --task-id "t-$nonce" "http://echo-origin.$NS.svc/a2a/get/$nonce"
       a2a -m CancelTask --task-id "t-$nonce" "http://echo-origin.$NS.svc/a2a/cancel/$nonce")"
rec="$(records echo-origin | jq -c --arg n "$nonce" '[.requests[] | select(.path|test("^/a2a/[a-z]+/"+$n+"$")) | {key: (.path|split("/")[2]), value: {h: (.headers|map({key: (.[0]|ascii_downcase), value: .[1]})|from_entries), b: (.body|fromjson)}}] | from_entries')"
# shellcheck disable=SC2016  # jq programs, not expanded here
check "a2a-caller: SendMessage, returnImmediately, SendStreamingMessage, GetTask and CancelTask bodies as A2A 1.0 JSON-RPC" \
  jqe --arg m "m-$nonce" --arg t "t-$nonce" 'length==5
    and (.send.b | .jsonrpc=="2.0" and .method=="SendMessage" and .params.message.parts==[{text:$m}] and (.params|has("configuration")|not))
    and (.async.b | .method=="SendMessage" and .params.configuration=={returnImmediately:true})
    and (.stream.b.method=="SendStreamingMessage" and .stream.h.accept=="text/event-stream")
    and (.get.b | .method=="GetTask" and .params=={id:$t}) and (.cancel.b | .method=="CancelTask" and .params=={id:$t})' <<<"$rec"
# shellcheck disable=SC2016
check "a2a-caller: A2A-Version 1.0, a fresh traceparent per call, bearer and extra header sent" \
  jqe --arg a "Bearer tok-$nonce" '([.[] | .h["a2a-version"]=="1.0" and .h.authorization==$a and (.h.traceparent|test("^00-[0-9a-f]{32}-[0-9a-f]{16}-01$"))] | all)
    and ([.[].h.traceparent] | unique | length==5) and .send.h["x-user-id"]=="forged"' <<<"$rec"
# shellcheck disable=SC2329  # called through check
no_token_printed() { ! grep -qF "tok-$nonce" <<<"$out" && grep -q '"Authorization", "redacted:sha256=' <<<"$out"; }
check "a2a-caller: bearer printed only as a hash" no_token_printed

# 5. hook-sender: the seven modes, received by echo-origin and checked there with a second
#    implementation of the two signature formats (08 §2.4)
secret="whsec_$(head -c 24 /dev/urandom | base64)"   # throwaway test secret, passed via env, not printed
hbody='{"marker":"'"$nonce"'"}'
modes="valid wrong-secret tampered-body missing-signature github-valid github-wrong-secret github-tampered-body"
out=""
for m in $modes; do
  out+="$(k -n "$NS" exec deploy/hook-sender -- env HOOK_SECRET="$secret" hook-sender "$m" --body "$hbody" "http://echo-origin.$NS.svc/hook/$m/$nonce" 2>&1)"$'\n'
done
check "hook-sender: seven modes delivered (200 from echo-origin)" \
  [ "$(jq -r 'select(.event=="end") | .status' <<<"$out" | tr -d '\n')" = 200200200200200200200 ]
rec="$(records echo-origin)"
verify='
import base64, hashlib, hmac, json, os, sys
secret, nonce, sent = os.environ["HOOK_SECRET"], sys.argv[1], sys.argv[2]
recs = {r["path"].split("/")[2]: r for r in json.load(sys.stdin)["requests"]
        if r["path"].startswith("/hook/") and r["path"].endswith("/" + nonce)}
def hdr(r, name):
    v = [x[1] for x in r["headers"] if x[0].lower() == name]
    return v[0] if v else None
def std(r):  # Standard Webhooks v1
    sig = hdr(r, "webhook-signature")
    if sig is None:
        return None
    s = secret[len("whsec_"):]
    msg = ("%s.%s.%s" % (hdr(r, "webhook-id"), hdr(r, "webhook-timestamp"), r["body"])).encode()
    return sig == "v1," + base64.b64encode(hmac.new(base64.b64decode(s), msg, hashlib.sha256).digest()).decode()
def gh(r):  # GitHub
    sig = hdr(r, "x-hub-signature-256")
    if sig is None:
        return None
    return sig == "sha256=" + hmac.new(secret.encode(), r["body"].encode(), hashlib.sha256).hexdigest()
# mode: (Standard Webhooks signature verifies, GitHub signature verifies, body as given); None = header absent
want = {"valid": (True, None, True), "wrong-secret": (False, None, True), "tampered-body": (False, None, False),
        "missing-signature": (None, None, True), "github-valid": (None, True, True),
        "github-wrong-secret": (None, False, True), "github-tampered-body": (None, False, False)}
bad = 0
for mode, w in want.items():
    r = recs.get(mode)
    got = (std(r), gh(r), r["body"] == sent) if r else "no record"
    ids = r and (mode.startswith("github-") or (hdr(r, "webhook-id") and hdr(r, "webhook-timestamp")))
    if got != w or not ids:
        bad += 1
        print("hook-sender %s: got %s, want %s" % (mode, got, w))
sys.exit(bad)
'
# shellcheck disable=SC2329  # called through check
hook_verify() { k -n "$NS" exec -i deploy/hook-sender -- env HOOK_SECRET="$secret" python -c "$verify" "$nonce" "$hbody" <<<"$rec"; }
check "hook-sender: signatures verify for valid and github-valid only; missing-signature has none; tampered bodies differ" hook_verify
# shellcheck disable=SC2329  # called through check
no_secret() { ! grep -qF -e "$secret" -e "${secret#whsec_}" <<<"$out$rec"; }
check "hook-sender: secret neither printed nor sent" no_secret

echo "failures: $FAILS"
exit "$FAILS"
