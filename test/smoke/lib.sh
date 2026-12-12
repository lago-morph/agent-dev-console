# shellcheck shell=bash
# Helpers of the slice smoke checks (bead adc-tiy.3). Sourced by a check: . "$SMOKE_LIB"
# Only these two; see README.md.

# k <kubectl arguments>: kubectl against the context of this run. Every call names the context;
# nothing ever switches the current context.
k() { kubectl --context "${SMOKE_CONTEXT:?SMOKE_CONTEXT is not set: run the check through run.sh}" "$@"; }

# wait_until <seconds> <command> [<argument>...]: runs the command about once a second until it
# succeeds (status 0) or <seconds> have passed. Status 1 and a line on standard error when the
# time ran out. The bounded wait of docs/10 §2: use it instead of a fixed sleep.
wait_until() {
  local limit="$1" deadline
  shift
  deadline=$((SECONDS + limit))
  until "$@"; do
    if [ "$SECONDS" -ge "$deadline" ]; then
      printf 'wait_until: not true after %ss: %s\n' "$limit" "$*" >&2
      return 1
    fi
    sleep 1
  done
}
