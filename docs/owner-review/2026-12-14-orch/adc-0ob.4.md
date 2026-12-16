# adc-0ob.4 — Release 0.1 check: test coverage and security sweep

Scope: everything merged after the MVP acceptance run (release candidate 3e54aae) up to PR #224:
session viewer, act as user, debug log Worker, Endpoint URL list, Credential adminConnect
default, phone layout, per-origin Connection credentials. Full results are in the comment on bead
adc-0ob.4. Only the items below need a decision.

1. OWNER (security posture, Medium; High where an admin opens a Connection to users): a
   `secretRef` slot can name **any** Secret in the console namespace. This includes the console's
   own Secrets (`adc-gitops-token`, `adc-oidc-client-secret`, the session and identity keys) and
   the value Secret `adc-cred-<c>` of an adminConnect Credential. The egress
   `AgentgatewayPolicy` lives in that namespace too, so it injects the value on every request to
   the origin. A user who may edit a Connection can therefore send the GitOps token, or an
   admin-only Credential, to a host they choose. The same holds for a GitRepository
   `auth.secretRef`. adminConnect does not check a `secretRef`, because it names no console
   object (docs/00 §19.2: "neither checked nor prevented").
   - What protects this today: with the shipped defaults, Connections and GitRepositories are
     adminEdit, so only admins create and edit them.
   - Why it matters now: §30 makes adminConnect the guard for Credentials, and a `secretRef`
     goes around that guard.
   - Options: (a) keep, and document that opening a Connection or GitRepository to users exposes
     every console-namespace Secret; (b) only admins may set or change a `secretRef` slot
     (PolicyEngine: a `secretRef` association counts as adminConnect, about 1 day with tests);
     (c) refuse `secretRef` names the chart owns (`adc-*`).
   - Recommended: (b). Bead adc-0ob.6 carries the fix once you choose.
2. OWNER (demo only, Medium): the kagent UI on the MVP cluster
   (`kubectl port-forward --address 0.0.0.0 svc/kagent-ui 8082:8080`, with nginx injecting an
   Endpoint-principal JWT chosen by the `adc_as` cookie) has no sign-in. Anyone who reaches port
   8082 on the host can:
   - read every Endpoint's sessions;
   - call every Runtime Agent as any Endpoint principal, which bypasses the Inbound Auth Proxy.

   Who can reach it:
   - Checked: the kind node reaches it at the Docker bridge address `172.18.0.1:8082`. So can
     every container on the host and every cluster pod without an egress policy.
   - From the WSL setup (NAT mode, eth0 on 172.30.x): the Windows host can reach it too.
   - The Cloudflare tunnel does not route to it: its ingress has only the console and Endpoint
     hosts.

   Proposal: bind it to `--address 127.0.0.1`. WSL's localhost forwarding keeps the Windows
   browser working. Not changed, because it is intentionally demo-only.
3. ACCEPTED (Low): a transcript is reached through the Runtime Agent name `<worker>-<model>` and
   the principal `endpoint:<e>`. If kagent keeps sessions after an Agent is deleted, then a new
   Worker with a deleted Worker's name (and the same Model) shows the old Worker's sessions to
   its editors. Accepted: names are reused rarely. A fix needs a Worker-scoped key in kagent's
   session store, which kagent does not have.
4. ACCEPTED (Low): with the console admitted to kagent :8083, any process in a console pod could
   call kagent as any principal (kagent does not verify the JWT signature, SP-05). The console
   already writes every Agent, so this adds no capability. The `platform/netpol` smoke test does
   not check the new rule yet (bead adc-0ob.7).
