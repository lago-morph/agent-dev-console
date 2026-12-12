#!/usr/bin/env bash
# Builds (or converges) the MVP platform: the kind cluster with Calico (cluster.sh), then each
# area's install.sh in the order of AREAS (lib.sh). Idempotent.
. "$(dirname "$0")/lib.sh"
"$PLATFORM_DIR/cluster.sh"
for area in "${AREAS[@]}"; do
  [ -x "$PLATFORM_DIR/$area/install.sh" ] || { log "area $area: not built yet, skipped"; continue; }
  log "area $area"
  "$PLATFORM_DIR/$area/install.sh"
done
