#!/usr/bin/env bash
# S1 objects (docs/10 §6.2 S1): create, edit, rename and delete one object of every kind, one
# commit each naming the actor (AC-GITOPS-01); the objects are ConfigMaps in git (AC-GITOPS-10)
# and, after ArgoCD's sync, the same ConfigMaps in the cluster (AC-GITOPS-11); a rename keeps
# the file, the relations and the id, and a rename to a taken name is refused (AC-WORKER-23,
# console part); in-use refusal (AC-DEL-03); conflicting edit (AC-WORKER-12); a user cannot
# change an admin-locked object (AC-PERM-08). Credential values are 40-credentials.
# shellcheck source=SCRIPTDIR/../lib.sh
. "$SMOKE_LIB"
# shellcheck source=SCRIPTDIR/../console.bash
. "$(dirname "$0")/../console.bash"

S="$(smoke_suffix)"
login alice
login bob
login carol

# mutate <who> <METHOD> <path> <want status> [<body>]: one write from the current head; checks
# the status and, for a success, that exactly one commit naming <who>'s sub was added; for a
# refusal, that no commit was added.
mutate() {
  local who="$1" method="$2" path="$3" want="$4" body="${5:-}" before
  head_commit "$who"; before="$BASE"
  api "$who" "$method" "$path" "$body"
  expect_status "$want" "$who $method $path" || { echo "$API_BODY" >&2; return 1; }
  case "$want" in
    2??) commit_check "$API_COMMIT" "$before" "sub-$who" ;;
    *)
      local body_refused="$API_BODY"
      head_commit "$who"
      API_BODY="$body_refused"
      [ "$BASE" = "$before" ] || { echo "$who $method $path: refused, but the head moved to $BASE" >&2; return 1; }
      ;;
  esac
}

# get_spec <plural> <name>: the object's spec as compact JSON (as bob, who may read every kind).
get_spec() {
  BASE='' api bob GET "/api/v1/$1/$2"
  expect_status 200 "GET /api/v1/$1/$2"
  jq -c .spec <<<"$API_BODY"
}

# git_file <plural> <name>: the path of the object's file in the GitOps clone, found by its name
# label (the file name is the hidden id).
git_file() {
  local dir f
  dir="$(gitops_sync)"
  git -C "$dir" checkout --quiet --detach origin/HEAD
  f="$(grep -l -x "    console.adc.dev/name: $2" "$dir/console/$1/"*.yaml 2>/dev/null | head -1 || true)"
  [ -n "$f" ] || { echo "no file for $1/$2 in console/$1/" >&2; return 1; }
  printf '%s\n' "$f"
}

# ---- create one object of every kind (admin-only kinds as alice, the others as bob) -----------
mutate alice POST /api/v1/credentials 201 \
  "{\"metadata\":{\"name\":\"key-$S\"},\"spec\":{\"type\":\"api-key\"},\"value\":{\"data\":\"CANARY-s1key-$(head -c16 /dev/urandom | od -An -tx1 | tr -d ' \n')\"}}"
mutate alice POST /api/v1/credentials 201 \
  "{\"metadata\":{\"name\":\"tok-$S\"},\"spec\":{\"type\":\"bearer-token\"},\"value\":{\"data\":\"CANARY-s1tok-$(head -c16 /dev/urandom | od -An -tx1 | tr -d ' \n')\"}}"
mutate alice POST /api/v1/models 201 \
  "{\"metadata\":{\"name\":\"model-$S\"},\"spec\":{\"provider\":\"anthropic\",\"modelId\":\"claude-haiku-5-5\",\"baseUrl\":\"https://api.anthropic.com\",\"credentialRef\":{\"name\":\"key-$S\"},\"fields\":{\"maxTokens\":1024}}}"
mutate alice POST /api/v1/connections 201 \
  "{\"metadata\":{\"name\":\"conn-$S\"},\"spec\":{\"egress\":{\"origins\":[{\"name\":\"echo\",\"origin\":\"https://echo-a.test\",\"rules\":[{\"path\":\"/items\",\"methods\":[\"GET\"]}]}]}}}"
mutate alice POST /api/v1/gitrepositories 201 \
  "{\"metadata\":{\"name\":\"repo-$S\"},\"spec\":{\"url\":\"https://github.com/example/repo\",\"auth\":{\"scheme\":\"bearer\",\"secretRef\":{\"name\":\"git-token\",\"key\":\"token\"}}}}"
mutate alice POST /api/v1/endpoints 201 \
  "{\"metadata\":{\"name\":\"ep-$S\"},\"spec\":{\"type\":\"bearer-token\",\"credentialRef\":{\"name\":\"tok-$S\"}}}"
mutate bob POST /api/v1/prompts 201 "{\"metadata\":{\"name\":\"p-$S\"},\"spec\":{\"text\":\"You review code.\"}}"
mutate bob POST /api/v1/prompts 201 "{\"metadata\":{\"name\":\"q-$S\"},\"spec\":{\"text\":\"Be brief.\"}}"
mutate bob POST /api/v1/workers 201 \
  "{\"metadata\":{\"name\":\"w-$S\"},\"spec\":{\"systemPrompt\":[{\"promptRef\":{\"name\":\"p-$S\"}},{\"text\":\"Answer in English.\"}],\"modelRefs\":[{\"name\":\"model-$S\"}],\"connectionRefs\":[{\"name\":\"conn-$S\"}],\"gitRepositoryRefs\":[{\"name\":\"repo-$S\"}],\"endpointRefs\":[{\"name\":\"ep-$S\"}]}}"

# plural:name:actor of every object (the actor that may edit it).
objects=("credentials:key-$S:alice" "credentials:tok-$S:alice" "models:model-$S:alice"
  "connections:conn-$S:alice" "gitrepositories:repo-$S:alice" "endpoints:ep-$S:alice"
  "prompts:p-$S:bob" "workers:w-$S:bob")

# ---- AC-GITOPS-10: one ConfigMap file per object ------------------------------------------------
for o in "${objects[@]}"; do
  IFS=: read -r plural name _ <<<"$o"
  f="$(git_file "$plural" "$name")"
  id="$(basename "$f" .yaml)"
  kind="$(yaml_json <"$f" | jq -r '.metadata.labels["console.adc.dev/kind"]')"
  got="$(yaml_json <"$f" | jq -c '[.apiVersion, .kind, .metadata.name, .metadata.namespace,
    (.data | keys), (.metadata | has("uid") or has("resourceVersion") or has("managedFields")), has("status")]')"
  want="$(jq -cn --arg n "$kind.$id" --arg ns "$NAMESPACE" '["v1","ConfigMap",$n,$ns,["spec.yaml"],false,false]')"
  [ "$got" = "$want" ] || { echo "$f: got $got, want $want" >&2; exit 1; }
done

# ---- AC-GITOPS-11: the same ConfigMaps in the cluster after the sync ---------------------------
head_commit bob
wait_synced "$BASE"
for o in "${objects[@]}"; do
  IFS=: read -r plural name _ <<<"$o"
  f="$(git_file "$plural" "$name")"
  cm="$(yaml_json <"$f" | jq -r .metadata.name)"
  want="$(yaml_json <"$f" | jq -cS '{data, labels: .metadata.labels, annotations: .metadata.annotations}')"
  got="$(k -n "$NAMESPACE" get configmap "$cm" -o json \
    | jq -cS '{data, labels: .metadata.labels, annotations: (.metadata.annotations // {} | with_entries(select(.key | startswith("console.adc.dev/"))))}')"
  [ "$got" = "$want" ] || { echo "ConfigMap $cm in the cluster differs from $f: got $got, want $want" >&2; exit 1; }
done

# ---- edit: one field of every object -----------------------------------------------------------
for o in "${objects[@]}"; do
  IFS=: read -r plural name who <<<"$o"
  spec="$(get_spec "$plural" "$name")"
  mutate "$who" PUT "/api/v1/$plural/$name" 200 \
    "$(jq -c --arg n "$name" '{metadata: {name: $n}, spec: (. + {description: "edited by the S1 smoke"})}' <<<"$spec")"
done

# ---- AC-PERM-08: bob cannot change an admin-locked object --------------------------------------
mutate alice POST /api/v1/prompts 201 \
  "{\"metadata\":{\"name\":\"locked-$S\"},\"flags\":{\"adminEdit\":true},\"spec\":{\"text\":\"Locked.\"}}"
mutate bob PUT "/api/v1/prompts/locked-$S" 403 "{\"metadata\":{\"name\":\"locked-$S\"},\"spec\":{\"text\":\"Changed.\"}}"
[ "$(jq -r '.violations[0].reason // empty' <<<"$API_BODY")" = adminEdit ] \
  || { echo "bob's edit of locked-$S: want reason adminEdit, got $API_BODY" >&2; exit 1; }
mutate alice DELETE "/api/v1/prompts/locked-$S" 200

# ---- AC-WORKER-12: two edits from the same commit; the second conflicts ------------------------
spec="$(get_spec workers "w-$S")"
head_commit bob; c0="$BASE"
BASE="$c0" api bob PUT "/api/v1/workers/w-$S" "$(jq -c --arg n "w-$S" '{metadata: {name: $n}, spec: (. + {description: "bob"})}' <<<"$spec")"
expect_status 200 "bob's edit of w-$S"
c1="$API_COMMIT"
BASE="$c0" api carol PUT "/api/v1/workers/w-$S" "$(jq -c --arg n "w-$S" '{metadata: {name: $n}, spec: (. + {description: "carol"})}' <<<"$spec")"
expect_status 409 "carol's conflicting edit of w-$S"
if [ "$(jq -r .code <<<"$API_BODY")" != mergeConflict ] || ! grep -qF "into $c1" <<<"$API_BODY" \
  || ! grep -q 'console/workers/' <<<"$API_BODY"; then
  echo "carol's conflict: want code mergeConflict naming $c1 and the Worker's file, got $API_BODY" >&2; exit 1
fi
head_commit bob
[ "$BASE" = "$c1" ] || { echo "after carol's conflict the head is $BASE, want bob's $c1" >&2; exit 1; }
[ "$(get_spec workers "w-$S" | jq -r .description)" = bob ] || { echo "w-$S does not hold bob's description" >&2; exit 1; }

# ---- AC-DEL-03: objects in use cannot be deleted -----------------------------------------------
mutate bob DELETE "/api/v1/prompts/p-$S" 409
jq -e --arg w "w-$S" '.code == "inUse" and any(.referrers[]; .kind == "Worker" and .name == $w)' <<<"$API_BODY" >/dev/null \
  || { echo "delete p-$S: want inUse with referrer Worker w-$S, got $API_BODY" >&2; exit 1; }
mutate bob DELETE "/api/v1/workers/w-$S" 409
jq -e --arg m "model-$S" '.code == "inUse" and (.referrers | length) == 0 and any(.contains[]; .kind == "Model" and .name == $m)' <<<"$API_BODY" >/dev/null \
  || { echo "delete w-$S: want inUse containing Model model-$S, got $API_BODY" >&2; exit 1; }

# ---- rename: every object; same file, same id, relations kept (AC-WORKER-23) -------------------
wfile="$(git_file workers "w-$S")"
for o in "${objects[@]}"; do
  IFS=: read -r plural name who <<<"$o"
  spec="$(get_spec "$plural" "$name")"
  mutate "$who" PUT "/api/v1/$plural/$name" 200 "$(jq -c --arg n "r$name" '{metadata: {name: $n}, spec: .}' <<<"$spec")"
done
[ "$(git_file workers "rw-$S")" = "$wfile" ] || { echo "the rename of w-$S moved its file" >&2; exit 1; }
got="$(get_spec workers "rw-$S" | jq -c '[.systemPrompt[0].promptRef.name, .modelRefs[0].name, .connectionRefs[0].name, .gitRepositoryRefs[0].name, .endpointRefs[0].name]')"
want="[\"rp-$S\",\"rmodel-$S\",\"rconn-$S\",\"rrepo-$S\",\"rep-$S\"]"
[ "$got" = "$want" ] || { echo "rw-$S relations after the renames: got $got, want $want" >&2; exit 1; }
mutate bob PUT "/api/v1/prompts/q-$S" 422 "{\"metadata\":{\"name\":\"rp-$S\"},\"spec\":{\"text\":\"Be brief.\"}}"
jq -e 'any(.fieldErrors[]; .code == "NameTaken")' <<<"$API_BODY" >/dev/null \
  || { echo "rename of q-$S to rp-$S: want NameTaken, got $API_BODY" >&2; exit 1; }

# ---- delete: relations first (an object that holds or is held by another is in use) ------------
ids=()
for o in "${objects[@]}"; do
  IFS=: read -r plural name _ <<<"$o"
  f="$(git_file "$plural" "r$name")"
  ids+=("$(yaml_json <"$f" | jq -r .metadata.name)")
done
mutate bob PUT "/api/v1/workers/rw-$S" 200 "{\"metadata\":{\"name\":\"rw-$S\"},\"spec\":{}}"
mutate bob DELETE "/api/v1/workers/rw-$S" 200
mutate bob DELETE "/api/v1/prompts/rp-$S" 200
mutate bob DELETE "/api/v1/prompts/q-$S" 200
mutate alice PUT "/api/v1/models/rmodel-$S" 200 \
  "{\"metadata\":{\"name\":\"rmodel-$S\"},\"spec\":{\"provider\":\"anthropic\",\"modelId\":\"claude-haiku-5-5\",\"baseUrl\":\"https://api.anthropic.com\",\"secretRef\":{\"name\":\"unused\",\"key\":\"key\"}}}"
mutate alice DELETE "/api/v1/models/rmodel-$S" 200
mutate alice PUT "/api/v1/endpoints/rep-$S" 200 "{\"metadata\":{\"name\":\"rep-$S\"},\"spec\":{\"type\":\"open\"}}"
mutate alice DELETE "/api/v1/endpoints/rep-$S" 200
mutate alice DELETE "/api/v1/connections/rconn-$S" 200
mutate alice DELETE "/api/v1/gitrepositories/rrepo-$S" 200
mutate alice DELETE "/api/v1/credentials/rkey-$S" 200
mutate alice DELETE "/api/v1/credentials/rtok-$S" 200

# After the sync the ConfigMaps are gone from the cluster (AC-GITOPS-11).
head_commit bob
wait_synced "$BASE"
gone() { [ -z "$(k -n "$NAMESPACE" get configmap "$1" --ignore-not-found -o name)" ]; }
for cm in "${ids[@]}"; do
  wait_until 60 gone "$cm" || { echo "ConfigMap $cm still in the cluster after its object was deleted" >&2; exit 1; }
done
