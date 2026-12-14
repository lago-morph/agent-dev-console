#!/usr/bin/env bash
# Structure check of the adc-harness image (bead adc-dfn; epic C8):
#   - the Dockerfile's default base is the pin in platform/versions.yaml
#     (kagent.images.golangADK) and the image was built from it;
#   - the image runs as 65532:65532, the UID/GID the installed kagent expects;
#   - curl, git and jq are present and run as that user.
# Usage: images/harness/check.sh <image>   (run from the repo root)
set -euo pipefail

image="${1:?usage: $0 <image>}"
expected_user="65532:65532"
fail=0
ok()  { echo "ok   $*"; }
bad() { echo "FAIL $*"; fail=1; }

pin="$(sed -n 's/^ *golangADK: *//p' platform/versions.yaml)"
[[ -n "$pin" ]] || { echo "FAIL no kagent.images.golangADK in platform/versions.yaml"; exit 1; }

dockerfile_base="$(sed -n 's/^ARG BASE_IMAGE=//p' images/harness/Dockerfile)"
if [[ "$dockerfile_base" == "$pin" ]]; then ok "Dockerfile base = versions.yaml pin ($pin)"
else bad "Dockerfile base '$dockerfile_base' != versions.yaml pin '$pin'"; fi

label_base="$(docker image inspect -f '{{index .Config.Labels "org.opencontainers.image.base.name"}}' "$image")"
if [[ "$label_base" == "$pin" ]]; then ok "image built from the pin"
else bad "image base label '$label_base' != pin '$pin'"; fi

user="$(docker image inspect -f '{{.Config.User}}' "$image")"
if [[ "$user" == "$expected_user" ]]; then ok "default user $user"
else bad "default user '$user', expected $expected_user"; fi

out="$(docker run --rm --entrypoint sh "$image" -c \
  'echo "id=$(id -u):$(id -g)"; for t in curl git jq; do command -v "$t" >/dev/null && "$t" --version >/dev/null 2>&1 && echo "tool=$t"; done; true' )" \
  || bad "container run failed"
grep -qx "id=$expected_user" <<<"$out" && ok "runs as $expected_user" || bad "runs as '$(sed -n 's/^id=//p' <<<"$out")'"
for t in curl git jq; do
  grep -qx "tool=$t" <<<"$out" && ok "$t present" || bad "$t missing or not runnable"
done

exit "$fail"
