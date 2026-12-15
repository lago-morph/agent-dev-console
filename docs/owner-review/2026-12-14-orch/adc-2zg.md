# S2 slice (adc-2zg): provisional decisions

Log of the S2 slice (a Worker runs and reaches the outside through Connections, on the MVP
cluster `kind-agent-dev-console-mvp`). Items marked ACCEPTED are recorded, not reviewed.

1. **ACCEPTED: the agents trust `adc-private-ca` through Substrate's egress proxy (bead
   adc-2zg.1).** Question: a Model's `baseUrl` must be `https://` (FR-205), so the S2 Models
   point at stub-llm's HTTPS listener, whose certificate comes from the private CA. Found on the
   cluster: an agent's HTTPS calls leave the sandbox through Substrate's `atenet-egress`, which
   terminates TLS and re-originates it, checking the upstream against the image's public roots
   ("invalid peer certificate: UnknownIssuer", 503 to the agent). The agent pod's own trust
   store is not used. Options: (a) the Substrate chart's `atenetEgress.upstreamCABundle` with a
   ConfigMap of the public roots plus the private root, written by the platform (area gateway);
   (b) bake the private root into the harness image (per-cluster CA, rebuild per cluster);
   (c) a public certificate for stub-llm (needs a public name and DNS). Chose (a): one value and
   one ConfigMap in `platform/`, nothing in the console or the chart. The public roots are the
   kind node's bundle (`/etc/ssl/certs/ca-certificates.crt`), so `api.anthropic.com` still
   verifies. If the owner prefers otherwise: drop the value and the step; small.
2. **ACCEPTED: test Model base URLs use the full Service name (bead adc-2zg.1).** The agent
   sandbox resolves only fully qualified names (`stub-llm.adc-stubs.svc` gave "no such host",
   `stub-llm.adc-stubs.svc.cluster.local` works). The S2 checks use
   `https://stub-llm.adc-stubs.svc.cluster.local:8443` (the certificate names it). Runtime
   behaviour; nothing to change in the console.
3. **ACCEPTED: the smoke checks call an agent on kagent's A2A port through a port-forward
   (bead adc-2zg.1).** The platform's NetworkPolicy lets only the console's ingress reach
   `kagent-controller:8083`, so a call from the `a2a-caller` pod times out; the checks use
   `kubectl port-forward` (as the spikes did) with a JWT whose signature kagent does not check (its
   trusted-proxy mode reads `sub` only). `test/smoke/agent.bash`, reusable by S3. Calls through
   an Endpoint are S3's.
4. **ACCEPTED: the sender of an inference request is Substrate's egress proxy (AC-MODEL-18,
   bead adc-2zg.1).** AC-MODEL-18 asks for "a Runtime Agent pod as source". Under Substrate
   every outbound call of an agent leaves through `ate-system/atenet-egress` (part of the
   runtime, not the console's agentgateway), so stub-llm records that pod's address. The check
   asserts: source in `atenet-egress`, not a pod of `adc-system` or `agentgateway-system`; the
   key is the Model's Credential (hash compared); no agentgateway backend, policy or route
   names stub-llm. The Tempo part of AC-MODEL-18 is S4's.
5. **ACCEPTED: the S2 checks switch the install to the S1 overlay with `helm upgrade`, not a
   fresh install (bead adc-2zg.1).** They need the scripted logins of mock-oidc
   (`test/smoke/s1/values-smoke.yaml`); a fresh install (`install-s1.sh`) is S1's (AC-INST-06)
   and would remove S3's objects on the shared cluster. The install is given back with
   `values-mvp.yaml` afterwards.
6. **ACCEPTED: the console's egress Gateway trusts `adc-private-ca` through the platform's
   GatewayClass parameters (bead adc-2zg.2).** A Connection's origin is reached with the proxy's
   trusted roots (`06` §3.4; `tls.caBundleRef` withdrawn r7), and echo-origin's certificate is
   private, so the proxy answered 503 "UnknownIssuer". Chose: `platform/gateway` sets
   AgentgatewayParameters `agentgateway-system/adc-platform` as GatewayClass `agentgateway`'s
   parameters: ConfigMap `adc-private-ca` (optional) at `/etc/adc-ca`,
   `SSL_CERT_DIR=/etc/ssl/certs:/etc/adc-ca` (public roots kept; checked: api.github.com and
   echo-origin both 200, and public still 200 without the ConfigMap). Nothing in the console or
   the chart; the `ADC_NO_IPV6` env moved into the same parameters object (one parametersRef per
   class). Alternative (a chart value for a CA bundle) adds a withdrawn feature.
7. **ACCEPTED: S2 test origins use the Service name `echo-origin.adc-stubs.svc.cluster.local`
   (bead adc-2zg.2).** `echo-a.test` (the `08` §4 fixture name, in the certificate) does not
   resolve in the cluster; the Service name is in the same certificate.
8. **ACCEPTED: parts of the S2 egress rows left out (bead adc-2zg.2).** AC-EGRESS-04: the
   Anthropic origin with a non-inference path (Substrate's base policy admits the Model origin
   for every agent; inference routing is the runtime's, `09` A-55 accepted). AC-EGRESS-08 (b):
   the pod inspection is the agent's own view (`env`, git and netrc files in the sandbox), since
   the agents run in Substrate sandboxes, not pods of their own.
9. **ACCEPTED: the GitRepository check uses the install's GitOps repo and token (bead
   adc-2zg.3).** AC-GITREPO-15 wants a private GitHub repository with a read-only and a
   read-write token. The host has one token for the MVP GitOps repo (Secret
   `adc-system/adc-gitops-token`, from Vault through ESO), so the check points a GitRepository
   (Basic scheme, user `x-access-token`, `secretRef` to that Secret: no token handled by the
   check) at `$GITOPS_REPO`, pushes to a throwaway branch `s2-<run>` (ArgoCD follows `main`) and
   deletes it with the caller's git credentials. The read-only half (push refused by GitHub) is
   left out: it needs a second, read-only token; adding it is one more GitRepository in the check.
10. **ACCEPTED: a clone lives only within one conversation (bead adc-2zg.3).** A new A2A context
    starts with an empty `/data`; the identity check runs in the clone's context, and `#script:git
    push` runs the clone instructions first (as the generated prompt says), so it works in any
    context.
11. **ACCEPTED: AC-MODEL-08 runs with haiku and sonnet, the key from `~/.secrets/claude-api-key`
    (bead adc-2zg.4).** The host's Anthropic key file (override `S2_ANTHROPIC_KEY_FILE`) is read
    by `jq --rawfile` straight into the Credential request; it is never printed. `fable` and the
    trace part (the configured model id in Tempo) are left out: the trace is S4's, and two Models
    prove the path; a third is one more Model in the check. `maxTokens: 64` keeps the calls cheap.
