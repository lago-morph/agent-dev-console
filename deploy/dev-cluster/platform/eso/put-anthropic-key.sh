#!/usr/bin/env bash
# Puts the live Anthropic API key into Vault at adc/platform/anthropic (property value) so
# spikes can read it through ESO (ExternalSecret, remoteRef {key: platform/anthropic,
# property: value}). The key goes file -> stdin -> vault-0; it is never printed or on a command
# line. Source file: ~/.secrets/claude-api-key (the key itself, or KEY=value on one line).
# Idempotent (writes a new KV version only when the value changed).
. "$(dirname "$0")/../../lib.sh"
KEY_FILE="${ANTHROPIC_KEY_FILE:-${HOME}/.secrets/claude-api-key}"
[ -s "$KEY_FILE" ] || die "$KEY_FILE is missing"
key_from_file() { sed -e 's/^[A-Za-z_][A-Za-z0-9_]*=//' -e 's/^["'"'"']//' -e 's/["'"'"']$//' "$KEY_FILE" | head -n1 | tr -d '\r\n'; }

same="$( { vault_root kv get -field=value adc/platform/anthropic 2>/dev/null || true; } | cmp -s - <(key_from_file) && echo yes || echo no)"
if [ "$same" = yes ]; then
  log "adc/platform/anthropic is up to date"
else
  log "writing adc/platform/anthropic (value from $KEY_FILE)"
  key_from_file | vault_root_stdin kv put adc/platform/anthropic value=- >/dev/null
fi
log "stored value length: $(vault_root kv get -field=value adc/platform/anthropic | wc -c) bytes"
