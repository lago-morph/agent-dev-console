#!/usr/bin/env bash
# Fixture check of the self-test (smoke_test.go), not a slice check.
# shellcheck source=SCRIPTDIR/../../lib.sh
. "$SMOKE_LIB"
k get namespace ok >/dev/null
echo "want 3 replicas, got 1"
exit 1
