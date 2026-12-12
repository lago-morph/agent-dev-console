#!/usr/bin/env bash
# Smoke test of the whole MVP platform: cluster-smoke.sh, then each area's smoke.sh in the order
# of AREAS (lib.sh). Exit 1 if any of them fails.
. "$(dirname "$0")/lib.sh"
failed=()
"$PLATFORM_DIR/cluster-smoke.sh" || failed+=(cluster)
for area in "${AREAS[@]}"; do
  [ -x "$PLATFORM_DIR/$area/smoke.sh" ] || continue
  "$PLATFORM_DIR/$area/smoke.sh" || failed+=("$area")
done
if [ "${#failed[@]}" -eq 0 ]; then echo "PLATFORM PASS"; else echo "PLATFORM FAIL: ${failed[*]}"; exit 1; fi
