#!/usr/bin/env bash
# S3 reachability (docs/10 §6.2 S3; AC-ENDPOINT-06; bead adc-80w.1): every fixture Endpoint has
# exactly one side route per side, on the side's Gateway (adc-internal, adc-edge), Accepted;
# internal side: the Endpoint hostname resolves in the cluster to adc-internal's address and
# serves a publicly trusted certificate for it (the wildcard *.mvp.int.shareplay.com); external
# side: external-dns published the hostname in the public zone (its ownership record names a
# side route) and a call through Cloudflare and the tunnel reaches the proxy. A call without a
# token on s3-bearer gets the proxy's 401 on both sides.
# shellcheck source=SCRIPTDIR/../lib.sh
. "$SMOKE_LIB"
# shellcheck source=SCRIPTDIR/../console.bash
. "$(dirname "$0")/../console.bash"
# shellcheck source=SCRIPTDIR/fixture.bash
. "$(dirname "$0")/fixture.bash"

login bob
s3_urls
fail=0
host_of() { local h="${1#https://}"; printf '%s\n' "${h%%/*}"; }
HOST_INT="$(host_of "$BASE_INT")"
HOST_EXT="$(host_of "$BASE_EXT")"

# Side routes: one per Endpoint and side, on the right Gateway, for the side hostname, Accepted.
for e in s3-open s3-bearer s3-bearer2 s3-hook s3-hook2; do
  for side in internal:adc-internal:"$HOST_INT" external:adc-edge:"$HOST_EXT"; do
    IFS=: read -r s gw host <<<"$side"
    r="adc-ep-$e-$s"
    got="$(k -n "$NAMESPACE" get httproute "$r" -o jsonpath='{.spec.parentRefs[0].name} {.spec.hostnames[0]} {.status.parents[0].conditions[?(@.type=="Accepted")].status}' 2>/dev/null || true)"
    [ "$got" = "$gw $host True" ] || { echo "route $r: got '$got', want '$gw $host True'" >&2; fail=1; }
  done
  n="$(k -n "$NAMESPACE" get httproute -o name | grep -c "/adc-ep-$e-" || true)"
  [ "$n" = 2 ] || { echo "Endpoint $e has $n side routes, want 2" >&2; fail=1; }
done

# Internal side: DNS in the cluster (BIND through CoreDNS) and the certificate.
gw_addr="$(k -n "$NAMESPACE" get gateway adc-internal -o jsonpath='{.status.addresses[0].value}')"
tls="$(k -n "$S3_STUBS" exec deploy/a2a-caller -- python3 -c '
import socket, ssl, sys
h = sys.argv[1]
a = socket.gethostbyname(h)
c = ssl.create_default_context().wrap_socket(socket.create_connection((a, 443), 10), server_hostname=h)
print(a, ",".join(v for k, v in c.getpeercert()["subjectAltName"]))' "$HOST_INT" 2>&1 || true)"
[ "$tls" = "$gw_addr *.mvp.int.shareplay.com" ] \
  || { echo "internal $HOST_INT: got '$tls', want '$gw_addr *.mvp.int.shareplay.com' (address of adc-internal, trusted wildcard certificate)" >&2; fail=1; }

# External side: the public record (external-dns ownership TXT of the CNAME to the tunnel) and
# a public address, from Cloudflare's DNS-over-HTTPS resolver.
published() { doh "extdns-cname-$HOST_EXT" TXT | grep -F 'external-dns/owner=adc-mvp-external,external-dns/resource=httproute/adc-system/adc-ep-' >/dev/null; }
wait_until 180 published || { echo "no external-dns record for $HOST_EXT in the public zone" >&2; fail=1; }
wait_until 120 ext_resolve "$BASE_EXT" || { echo "$HOST_EXT has no public address" >&2; fail=1; }

# Both sides reach the proxy: no token on a bearer-token Endpoint -> the proxy's 401.
want401='401 {"type":"https://adc.dev/problems/proxy/unauthenticated","title":"Unauthenticated","status":401,}'
got="$(problem_norm "$(in_call -t ping "$URL_INT_BEARER")")"
[ "$got" = "$want401" ] || { echo "internal call without token: got $got, want $want401" >&2; fail=1; }
if [ -n "${S3_EXT_ADDR:-}" ]; then
  got="$(problem_norm "$(ext_call -t ping "$URL_EXT_BEARER")")"
  [ "$got" = "$want401" ] || { echo "external call without token: got $got, want $want401" >&2; fail=1; }
fi
exit "$fail"
