#!/usr/bin/env bash
# Fixture check of the self-test (smoke_test.go), not a slice check.
# A failing command at the start of a pipe must fail the check.
false | cat
echo "not reached"
