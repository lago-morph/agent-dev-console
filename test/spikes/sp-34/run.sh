#!/usr/bin/env bash
# SP-34: shipped Anthropic models.providers fields and models.commonFields vs the installed kagent
# ModelConfig CRD (00 §21.10; 05 §3.2.1 / 04 §9.1 values; 06 §3.2 mapping). Idempotent.
# Prints PASS / FAIL / OBSERVED per case.
#   SKIP_WIRE=1  skip the stub-llm / echo-origin wire checks (Agent sp34-stub in adc-runtime)
#   SKIP_LLM=1   skip the real Anthropic calls (Agent sp34-real in adc-runtime)
#   MODELS="…"   models for the real-call matrix (default: the four shipped model ids)
#   KEEP=1       keep the objects at the end (default: delete everything this script created)
set -uo pipefail
here=$(cd "$(dirname "$0")" && pwd)
M=$here/manifests
CTX=kind-agent-dev-console-dev
k() { kubectl --context "$CTX" "$@"; }
fails=0
pass() { echo "PASS     $*"; }
fail() { echo "FAIL     $*"; fails=$((fails+1)); }
obs()  { echo "OBSERVED $*"; }
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT

echo "== versions"
k -n kagent get deploy kagent-controller -o jsonpath='{.spec.template.spec.containers[0].image}{"\n"}'
k get crd modelconfigs.api.kagent.dev -o jsonpath='{range .spec.versions[*]}{.name} served={.served} storage={.storage}{"\n"}{end}'

# ---- A. shipped field set (copied from docs 05 §3.2.1 / 04 §9.1, MVP: anthropic + commonFields)
# path = JSON path below ModelConfig.spec (06 §3.2); type = chart type; values/default as shipped.
cat > "$tmp/shipped.json" <<'EOF'
[
 {"set":"anthropic","name":"maxTokens",        "path":"anthropic.maxTokens",     "type":"integer"},
 {"set":"anthropic","name":"temperature",      "path":"anthropic.temperature",   "type":"decimal"},
 {"set":"anthropic","name":"topP",             "path":"anthropic.topP",          "type":"decimal"},
 {"set":"anthropic","name":"topK",             "path":"anthropic.topK",          "type":"integer"},
 {"set":"anthropic","name":"promptCaching",    "path":"anthropic.promptCaching", "type":"boolean","default":false},
 {"set":"anthropic","name":"cacheTTL",         "path":"anthropic.cacheTTL",      "type":"enum","values":["5m","1h"],"default":"5m"},
 {"set":"common",   "name":"stream",           "path":"stream",                  "type":"boolean","default":true},
 {"set":"common",   "name":"defaultHeaders",   "path":"defaultHeaders",          "type":"json"},
 {"set":"common",   "name":"tls.disableVerify","path":"tls.disableVerify",       "type":"boolean","default":false},
 {"set":"model",    "name":"baseUrl (Model.baseUrl)","path":"anthropic.baseUrl", "type":"string"}
]
EOF
k get crd modelconfigs.api.kagent.dev -o json \
  | jq '.spec.versions[] | select(.storage) | .schema.openAPIV3Schema.properties.spec' > "$tmp/spec.json"

echo "== A. CRD schema vs shipped fields"
# chart type -> expected CRD schema (06 §3.2: decimal written as string; json = object)
while IFS=$'\t' read -r verdict name msg; do
    case $verdict in PASS) pass "$name — $msg";; FAIL) fail "$name — $msg";; *) obs "$name — $msg";; esac
  done < <(jq -r --slurpfile s "$tmp/spec.json" '
  def node($p): reduce ($p|split("."))[] as $seg ($s[0]; .properties[$seg]);
  def want($t): {"integer":"integer","decimal":"string","boolean":"boolean","enum":"string","json":"object","string":"string"}[$t];
  .[] | . as $f | node($f.path) as $n |
  if $n == null then "FAIL\t\($f.name)\tnot in CRD (spec.\($f.path))"
  else
    [ (if $n.type == want($f.type) then "type ok (\($f.type) -> CRD \($n.type)\(if $n.format then "/"+$n.format else "" end))" else "TYPE MISMATCH (\($f.type) vs CRD \($n.type))" end),
      (if $f.type == "enum" then (if ($n.enum|sort) == ($f.values|sort) then "enum ok \($n.enum)" else "ENUM MISMATCH CRD \($n.enum) vs \($f.values)" end) else empty end),
      (if $f.type == "json" then "CRD additionalProperties.type=\($n.additionalProperties.type // "any")" else empty end),
      (if $f.type == "decimal" then "CRD pattern=\($n.pattern // "none")" else empty end),
      (if ($f|has("default")) or ($n|has("default")) then (if $f.default == $n.default then "default ok (\($n.default))" else "DEFAULT DIFFERS chart=\($f.default) CRD=\($n.default)" end) else empty end),
      (if $n.minimum != null or $n.maximum != null then "CRD min=\($n.minimum) max=\($n.maximum)" else "CRD no min/max" end)
    ] | join("; ") as $msg |
    (if ($msg|test("MISMATCH")) then "FAIL" elif ($msg|test("DIFFERS")) then "OBSERVED" else "PASS" end) + "\t\($f.name)\tspec.\($f.path): \($msg)"
  end' "$tmp/shipped.json")
# CRD fields of the anthropic block not shipped (would be missing from the chart)
extra=$(jq -r --slurpfile f "$tmp/shipped.json" '.properties.anthropic.properties | keys[] as $k
  | select([$f[0][] | select(.path == "anthropic.\($k)")] | length == 0) | $k' "$tmp/spec.json" | paste -sd, -)
if [ -z "$extra" ]; then pass "every CRD anthropic.* property is shipped (or is Model.baseUrl)"; else fail "CRD anthropic.* not shipped: $extra"; fi
obs "CRD anthropic.* properties: $(jq -r '.properties.anthropic.properties|keys|join(", ")' "$tmp/spec.json")"
obs "CRD spec-level properties (provider-independent): $(jq -r '.properties|keys - ["anthropic","openAI","azureOpenAI","ollama","gemini","geminiVertexAI","anthropicVertexAI","bedrock","sapAICore","foundry","mistral"]|join(", ")' "$tmp/spec.json")"

# ---- B. API-server validation (server-side dry-run) of edge values
echo "== B. server-side dry-run of single values"
# a previous run's cleanup deletes the namespace asynchronously: wait until it is gone
[ "$(k get ns spike-sp34 -o jsonpath='{.status.phase}' 2>/dev/null)" = Terminating ] && k wait --for=delete ns/spike-sp34 --timeout=180s >/dev/null
k apply -f "$M/00-namespace.yaml" >/dev/null
base='{"apiVersion":"api.kagent.dev/v1alpha3","kind":"ModelConfig","metadata":{"name":"sp34-probe","namespace":"spike-sp34"},"spec":{"provider":"Anthropic","model":"claude-haiku-5-5"}}'
dry() { # $1 expect accept|reject, $2 label, $3 jq patch on spec
  out=$(jq -c ".spec |= ($3)" <<<"$base" | k apply --dry-run=server -f - 2>&1); rc=$?
  short=$(grep -m1 -o -E 'spec[.a-zA-Z0-9-]*:? [^*]*|strict decoding error: .*|created \(server dry run\)' <<<"$out" | head -c 160)
  if { [ "$1" = accept ] && [ $rc = 0 ]; } || { [ "$1" = reject ] && [ $rc != 0 ]; }; then
    pass "$2 -> ${1}ed: $short"
  else
    obs "$2 -> expected $1, got rc=$rc: $short"
  fi
}
dry accept "anthropic.cacheTTL \"1h\""                '.anthropic={cacheTTL:"1h"}'
dry reject "anthropic.cacheTTL \"10m\" (not in enum)"  '.anthropic={cacheTTL:"10m"}'
dry accept "anthropic.temperature \"0.5\" (string)"    '.anthropic={temperature:"0.5"}'
dry reject "anthropic.temperature 0.5 (JSON number)"   '.anthropic={temperature:0.5}'
dry reject "anthropic.topP 0.9 (JSON number)"         '.anthropic={topP:0.9}'
dry accept "anthropic.temperature \"abc\" (no pattern in CRD)" '.anthropic={temperature:"abc"}'
dry accept "anthropic.topP \"abc\" (no pattern in CRD)" '.anthropic={topP:"abc"}'
dry reject "anthropic.maxTokens \"64\" (string)"      '.anthropic={maxTokens:"64"}'
dry reject "anthropic.maxTokens 1.5"                  '.anthropic={maxTokens:1.5}'
dry accept "anthropic.maxTokens 0 (no minimum)"       '.anthropic={maxTokens:0}'
dry accept "anthropic.maxTokens -1 (no minimum)"      '.anthropic={maxTokens:-1}'
dry accept "anthropic.topK -5 (no minimum)"           '.anthropic={topK:-5}'
dry reject "anthropic.promptCaching \"true\""         '.anthropic={promptCaching:"true"}'
dry reject "stream \"false\""                         '.stream="false"'
dry reject "defaultHeaders {X-A: 1} (non-string)"     '.defaultHeaders={"X-A":1}'
dry reject "defaultHeaders {X-A: {b: c}} (nested)"    '.defaultHeaders={"X-A":{b:"c"}}'
dry reject "tls.disableVerify \"yes\""                '.tls={disableVerify:"yes"}'
dry reject "anthropic.thinking (unknown field)"       '.anthropic={thinking:{type:"adaptive"}}'
dry reject "anthropic.effort (unknown field)"         '.anthropic={effort:"high"}'
dry reject "anthropic block with provider OpenAI"     '.provider="OpenAI" | .anthropic={maxTokens:1}'
out=$(jq -c '.spec.anthropic={}' <<<"$base" | k apply --dry-run=server -o json -f - 2>&1)
obs "empty anthropic block is stored with API-server defaults: $(jq -c '{anthropic:.spec.anthropic, stream:.spec.stream, tls:.spec.tls}' <<<"$out" 2>/dev/null || echo "$out")"

# ---- C. one ModelConfig with every shipped field (non-default values): dry-run + apply + read back
echo "== C. ModelConfig with every shipped field (spike-sp34, CRD only)"
if k apply --dry-run=server -f "$M/10-modelconfig-all-fields.yaml" >/dev/null 2>"$tmp/err"; then pass "server-side dry-run accepted"; else fail "dry-run: $(cat "$tmp/err")"; fi
if k apply -f "$M/10-modelconfig-all-fields.yaml" >/dev/null 2>"$tmp/err"; then pass "apply accepted"; else fail "apply: $(cat "$tmp/err")"; fi
want=$(k create --dry-run=client -o json -f "$M/10-modelconfig-all-fields.yaml" | jq -S .spec)
got=$(k -n spike-sp34 get mc sp34-all-fields -o json | jq -S .spec)
if [ "$want" = "$got" ]; then pass "read back: spec identical to the manifest (nothing pruned or rewritten)"
else fail "read back differs: $(diff <(echo "$want") <(echo "$got") | head -20)"; fi

# ---- helpers for Agents in adc-runtime
rev() { k -n adc-runtime get agent "$1" -o jsonpath='{.status.latestSuccessfulRevision}' 2>/dev/null; }
wait_rev() { # $1 agent, $2 old revision: wait until the Agent rendered a new revision and is Ready
  for _ in $(seq 1 80); do r=$(rev "$1"); [ -n "$r" ] && [ "$r" != "$2" ] && break; sleep 3; done
  k -n adc-runtime wait --for=condition=Ready "agent/$1" --timeout=120s >/dev/null 2>&1
}
patch_mc() { # $1 agent, $2 modelconfig, $3 json merge patch
  local old; old=$(rev "$1")
  k -n adc-runtime patch mc "$2" --type merge -p "$3" >/dev/null
  wait_rev "$1" "$old"
}
call() { "$here/a2a-call.sh" "$1" "$2" 2>/dev/null | jq -r '(.result.task // .result) | (.status.state // "?") + " " + ([(.artifacts // [])[].parts[]?.text] | join(""))'; }
records() { k -n adc-stubs exec deploy/a2a-caller -- curl -s "http://$1.adc-stubs.svc:9090/_requests"; }
probe_rec() { # $1 stub, $2 probe value -> newest record with header x-sp34-probe = value
  records "$1" | jq -c --arg p "$2" '[.requests[] | select(any(.headers[]; .[0] == "x-sp34-probe" and .[1] == $p))] | last // empty'
}
runtime_error() { # $1 template prefix: newest model error from the runtime worker
  k -n adc-runtime logs deploy/kagent-default --since=90s 2>/dev/null | grep '^{' \
    | jq -rR --arg t "$1" 'fromjson? | select(.a2a.error? and ((.labels["ate.template.name"] // "")|startswith($t))) | .a2a.error' | tail -1
}

# ---- D. wire check: fields reach the provider request (stub-llm records body + headers)
if [ "${SKIP_WIRE:-}" = 1 ]; then obs "D. wire checks skipped (SKIP_WIRE=1)"; else
echo "== D. wire check via stub-llm / echo-origin (Agent adc-runtime/sp34-stub)"
k apply -f "$M/20-stub-agent.yaml" >/dev/null
k -n adc-runtime wait --for=condition=Ready agent/sp34-stub --timeout=240s >/dev/null 2>&1
stub=http://stub-llm.adc-stubs.svc.cluster.local:8080
# D1: every field with a non-default value (the manifest), fresh probe value per run
p="d1-$RANDOM"
patch_mc sp34-stub sp34-stub-all "{\"spec\":{\"stream\":false,\"defaultHeaders\":{\"X-Sp34-Probe\":\"$p\"},\"anthropic\":{\"baseUrl\":\"$stub\",\"maxTokens\":64,\"temperature\":\"0.5\",\"topP\":\"0.9\",\"topK\":40,\"promptCaching\":true,\"cacheTTL\":\"1h\"}}}"
a=$(call sp34-stub '#script:answer sp34-ok'); rec=$(probe_rec stub-llm "$p")
if [ -z "$rec" ]; then fail "D1 no stub-llm record with x-sp34-probe=$p (answer: $a; runtime: $(runtime_error sp34-stub))"; else
  b=$(jq -c '.body|fromjson' <<<"$rec")
  obs "D1 answer: $a; body: $(jq -c '{max_tokens,temperature,top_p,top_k,stream,system_cc:[.system[]?|.cache_control],last_tool_cc:([.tools[]?|select(.cache_control)|{name,cache_control}]),msg_cc:[.messages[].content[]?|.cache_control]}' <<<"$b")"
  jq -e '.max_tokens == 64' <<<"$b" >/dev/null && pass "maxTokens 64 -> body max_tokens 64" || fail "maxTokens not in body"
  jq -e '.temperature == 0.5' <<<"$b" >/dev/null && pass "temperature \"0.5\" -> body temperature 0.5 (number)" || fail "temperature not in body"
  jq -e '.top_p == 0.9' <<<"$b" >/dev/null && pass "topP \"0.9\" -> body top_p 0.9 (number)" || fail "topP not in body"
  jq -e '.top_k == 40' <<<"$b" >/dev/null && pass "topK 40 -> body top_k 40" || fail "topK not in body"
  jq -e '[.system[]?.cache_control.ttl, .messages[-1].content[-1].cache_control.ttl, ([.tools[]?|select(.cache_control)][-1].cache_control.ttl)] | all(. == "1h")' <<<"$b" >/dev/null \
    && pass "promptCaching true + cacheTTL 1h -> cache_control {type: ephemeral, ttl: 1h} on system, last tool, last message block" || fail "cache_control 1h not on system/tool/message"
  jq -e '.llm.stream == false' <<<"$rec" >/dev/null && pass "stream false -> non-streaming request (no stream member)" || fail "stream false not honoured"
  jq -e 'any(.headers[]; .[0] == "x-sp34-probe")' <<<"$rec" >/dev/null && pass "defaultHeaders X-Sp34-Probe -> request header x-sp34-probe" || fail "defaultHeaders not sent"
  obs "D1 headers sent: $(jq -r '[.headers[][0]]|join(",")' <<<"$rec")"
fi
# D2: shipped defaults left unset (stream, cacheTTL), promptCaching true, no sampling fields
p="d2-$RANDOM"
patch_mc sp34-stub sp34-stub-all "{\"spec\":{\"stream\":null,\"defaultHeaders\":{\"X-Sp34-Probe\":\"$p\"},\"anthropic\":{\"maxTokens\":null,\"temperature\":null,\"topP\":null,\"topK\":null,\"promptCaching\":true,\"cacheTTL\":null}}}"
obs "D2 stored spec after removing stream/cacheTTL/maxTokens: $(k -n adc-runtime get mc sp34-stub-all -o json | jq -c '{stream:.spec.stream, anthropic:.spec.anthropic}')"
a=$(call sp34-stub '#script:answer sp34-ok'); rec=$(probe_rec stub-llm "$p")
if [ -z "$rec" ]; then fail "D2 no record (answer: $a; runtime: $(runtime_error sp34-stub))"; else
  b=$(jq -c '.body|fromjson' <<<"$rec")
  obs "D2 answer: $a; body members: $(jq -c '.llm.members' <<<"$rec"); max_tokens=$(jq -c .max_tokens <<<"$b"); system cache_control=$(jq -c '[.system[]?|.cache_control]' <<<"$b")"
  jq -e '.llm.stream == true' <<<"$rec" >/dev/null && pass "stream unset (default true) -> streaming request" || fail "stream default not streaming"
  jq -e 'has("temperature") or has("top_p") or has("top_k") | not' <<<"$b" >/dev/null && pass "unset temperature/topP/topK -> not in body" || fail "unset sampling fields still sent"
  jq -e '.system[]?.cache_control | (.ttl // "5m") == "5m"' <<<"$b" >/dev/null && pass "cacheTTL default -> cache_control $(jq -c '[.system[]?.cache_control][0]' <<<"$b")" || fail "cacheTTL default not 5m"
fi
# D3/D4: tls.disableVerify against echo-origin (HTTPS, certificate from the private CA, trusted by
# nobody in the runtime path). The runtime's HTTPS goes through Substrate's egress gateway
# (ate-system/atenet-egress), which terminates it and opens its own TLS connection upstream.
for dv in true false; do
  p="d3-$dv-$RANDOM"
  patch_mc sp34-stub sp34-stub-all "{\"spec\":{\"stream\":false,\"tls\":{\"disableVerify\":$dv},\"defaultHeaders\":{\"X-Sp34-Probe\":\"$p\"},\"anthropic\":{\"baseUrl\":\"https://echo-origin.adc-stubs.svc.cluster.local\"}}}"
  a=$(call sp34-stub 'hello'); rec=$(probe_rec echo-origin "$p"); err=$(runtime_error sp34-stub)
  eg=$(k -n ate-system logs deploy/atenet-egress --since=60s 2>/dev/null | grep 'echo-origin.adc-stubs' | grep -oE 'upstream call failed: [^"]*' | tail -1 | head -c 120)
  if [ -n "$rec" ]; then
    obs "tls.disableVerify $dv -> request reached echo-origin ($(jq -r '.method+" "+.path' <<<"$rec"))"
  else
    obs "tls.disableVerify $dv -> echo-origin not reached; runtime: $(grep -oE '[0-9]{3} Service Unavailable[^"]*|x509[^"]*' <<<"$err" | head -1); atenet-egress: ${eg:-?}"
  fi
  [ "$dv" = true ] && dv_true_rec=$rec
done
[ -z "${dv_true_rec:-}" ] && obs "=> tls.disableVerify does not relax upstream certificate checks: the egress gateway verifies the origin itself (06 §3.2 commonFields row)"
k -n adc-runtime patch mc sp34-stub-all --type merge -p "{\"spec\":{\"tls\":{\"disableVerify\":true},\"anthropic\":{\"baseUrl\":\"$stub\"}}}" >/dev/null
fi

# ---- E. real Anthropic API: which shipped field values the provider accepts per shipped model id
if [ "${SKIP_LLM:-}" = 1 ]; then obs "E. real Anthropic calls skipped (SKIP_LLM=1)"; else
echo "== E. real Anthropic API (Agent adc-runtime/sp34-real, maxTokens 16)"
k apply -f "$M/30-real-agent.yaml" >/dev/null
k -n adc-runtime wait --for=condition=Ready externalsecret/sp34-anthropic --timeout=90s >/dev/null 2>&1
k -n adc-runtime wait --for=condition=Ready agent/sp34-real --timeout=240s >/dev/null 2>&1
models=${MODELS:-claude-haiku-5-5 claude-sonnet-5-5 claude-opus-5-5 claude-fable-5-2}
none='"temperature":null,"topP":null,"topK":null'
for m in $models; do
  for case in base temperature topP topK; do
    case $case in
      base)        s="$none";;
      temperature) s='"temperature":"0.5","topP":null,"topK":null';;
      topP)        s='"temperature":null,"topP":"0.9","topK":null';;
      topK)        s='"temperature":null,"topP":null,"topK":40';;
    esac
    # base = every shipped field except the sampling ones, non-default values (stream false, caching 1h, header)
    patch_mc sp34-real sp34-real-all "{\"spec\":{\"model\":\"$m\",\"stream\":false,\"defaultHeaders\":{\"X-Sp34-Probe\":\"e\"},\"tls\":{\"disableVerify\":false},\"anthropic\":{\"maxTokens\":16,\"promptCaching\":true,\"cacheTTL\":\"1h\",$s}}}"
    a=$(call sp34-real ping)
    if [[ $a == TASK_STATE_COMPLETED* ]]; then
      if [ $case = base ]; then pass "$m base (maxTokens 16, promptCaching, cacheTTL 1h, stream false, defaultHeaders, tls.disableVerify false) accepted: ${a#* }"
      else obs "$m + $case accepted by the provider"; fi
    else
      e=$(runtime_error sp34-real); msg="$(grep -oE '[0-9]{3} Bad Request' <<<"$e" | head -1) $(grep -oE '"message":"[^"]*"' <<<"$e" | head -1)"
      if [ $case = base ]; then fail "$m base rejected: $msg"; else obs "$m + $case REJECTED by the provider: $msg"; fi
    fi
  done
done
fi

# ---- cleanup
if [ "${KEEP:-}" = 1 ]; then obs "KEEP=1: objects left in place"; else
  k delete -f "$M/30-real-agent.yaml" --ignore-not-found >/dev/null 2>&1
  k delete -f "$M/20-stub-agent.yaml" --ignore-not-found >/dev/null 2>&1
  k delete -f "$M/00-namespace.yaml" --ignore-not-found --wait=false >/dev/null 2>&1
  echo "cleanup: sp34-* objects in adc-runtime and namespace spike-sp34 deleted"
fi
echo "---"
if (( fails )); then echo "SP-34: $fails FAIL"; exit 1; fi
echo "SP-34: no FAIL"
