#!/usr/bin/env bash
# Fixture check of the self-test (smoke_test.go), not a slice check.
# A failing command in the middle of the file must fail the check.
false
echo "not reached"
