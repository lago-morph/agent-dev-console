#!/usr/bin/env bash
# Fixture check of the self-test (smoke_test.go), not a slice check.
# shellcheck source=SCRIPTDIR/../../lib.sh
. "$SMOKE_LIB"
k get namespace second >/dev/null
