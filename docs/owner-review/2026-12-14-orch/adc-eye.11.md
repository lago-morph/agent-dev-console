# adc-eye.11 — ingress interface point (chart cleanup)

Provisional decisions (research: bead adc-eye.3, 2026-12-16).

1. ACCEPTED: **`ingress.profile: gateway | none`**, `cloudflare-tunnel` kept as a deprecated
   alias of `gateway` (install notes warn). The profile never configured the tunnel; it only
   decided whether the edge Gateway and the console route render. `ci/values-mvp.yaml` uses
   `gateway`. Rework if reverted: one enum value.
2. ACCEPTED: **`ingress.cloudflareTunnel` withdrawn** (rejected through `_withdrawn.tpl`):
   it accepted only `false` and cloudflared is the platform's (docs/00 §26.2 item 7).
3. ACCEPTED: **`gatewayClassName`** on `ingress.gateway` and `inbound.<side>.ingress.gateway`
   for the chart-rendered edge/side Gateways, default `agentgateway`. `adc-ingress` and
   `adc-egress` are runtime objects and untouched.
4. ACCEPTED: **console route on a bring-your-own Gateway**: with `ingress.gateway.create: false`
   (profile `gateway`) `adc-console` attaches to `ingress.gateway.{name, namespace,
   sectionName}`; `namespace` and `sectionName` are rejected with `create: true` (the chart
   renders in the release namespace and names the listener itself). The side gateway's
   `namespace` (already read by the console, docs/06 §6.2) is now accepted by the schema, with
   the same rule.
5. ACCEPTED: **no `inbound.<side>.ingress` in the chart defaults** (docs/06 §6.2, A-13: absent =
   no generated route). Only installs relying on the old implicit default block change; the
   owner's values set the block explicitly. To keep the MVP render byte-identical (the console
   configuration checksum restarts the console), `ci/values-mvp.yaml` now states the internal
   side Gateway's `annotations: {}`, which came from the old default.
