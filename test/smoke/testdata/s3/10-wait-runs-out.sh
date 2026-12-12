#!/usr/bin/env bash
# Fixture check of the self-test (smoke_test.go), not a slice check.
# shellcheck source=SCRIPTDIR/../../lib.sh
. "$SMOKE_LIB"
# The stand-in kubectl never finds this pod.
wait_until 1 k get pod never-there
