# C13 Runtime Adapter core (adc-6yi): provisional decisions, 2026-12-14

The owner was away and asked for decisions without waiting. Each item: question, options,
choice, why, what changes if the owner picks otherwise, cost of rework.

## Decompose (adc-w4m)

1. **Sub-package layout of `pkg/runtime/kagent` for C13, C14 and C15, and who owns the
   `RuntimeAdapter` implementation.** The three adapter epics share `pkg/runtime/kagent/**`;
   the docs (`04` §3.7) name sub-reconcilers but no packages. Options: one flat package with
   per-epic files; one sub-package per epic with the assembly in the root; one package per
   sub-reconciler. Choice:

   | Package | Owner | Contents |
   |---|---|---|
   | `pkg/runtime/kagent` (root) | C13 | `Adapter` implementing `runtime.RuntimeAdapter`: Helm `Config`, `Capabilities`, `PlatformTemplate`, composition of the three generators; the contract suite run |
   | `pkg/runtime/kagent/kobj` | C13 (others may add files) | shared helpers: ownership labels (`06` §1.3), canonical serialisation to `core.Manifest`; ESO `ExternalSecret` / `PushSecret` builders (adc-6yi.2, reused by C14 for gateway tokens) |
   | `pkg/runtime/kagent/agent` | C13 | CredentialSync, ModelSync, PromptSync, WorkerSync: `ExternalSecret adc-cred-<cred>`, `PushSecret adc-push-<id>`, `ModelConfig`, prompt ConfigMaps, per Runtime Agent `Agent` + merged `AgentTemplate`, `ConfigMap adc-worker-<w>` |
   | `pkg/runtime/kagent/egress` | C14 | ConnectionSync and GatewayToken: Connection / GitRepository objects, `adc-gwkeys-<c>`, per Runtime Agent with egress the token write, `EgressPolicy <a>-egress`, `ExternalSecret <a>-gw-token` (+ its PushSecret) |
   | `pkg/runtime/kagent/ingress` | C15 | EndpointSync and InboundSync: `adc-ep-<e>-<side>`, per Runtime Agent `<a>-inbound` with its policies, routing table ConfigMap |
   | `pkg/runtime/kagent/inboundpolicy` | F0 interface file; C15 the implementation files | `InboundPolicyGenerator` |

   Entry points (stubs merged in the skeleton, signatures owned by the sub-package's epic,
   which tells C13 on adc-6yi when it changes one): `egress.New(Config, credentials.CredentialStore)`
   with `Connection(ConnectionDesired)` and `Worker(ctx, WorkerDesired)`; `ingress.New(Config)`
   with `Endpoint(EndpointDesired)`, `Inbound(inbound.RouteTable)` and `Worker(WorkerDesired)`;
   all return `([]core.Manifest, error)`. The root maps `GenerateConnection` → egress,
   `GenerateEndpoint` / `GenerateInbound` → ingress, `GenerateCredential` / `GenerateModel` /
   `GeneratePrompt` → agent, and `GenerateWorker` → agent, then egress, then ingress on the
   same `WorkerDesired` (the generator core sorts the final set). Objects are built as
   `unstructured.Unstructured` (as `inboundpolicy` does), so no kagent or agentgateway Go
   module is imported. Goldens live in each sub-package's `testdata/`; one envtest dry-run
   harness (adc-6yi.6) runs over all of them. Why: each epic edits only its own directory,
   the root is the only place that knows all three, and no import cycle is possible (the
   sub-packages import only `kobj`, never the root or each other). If the owner wants
   another layout: moving files between packages and renaming imports. Cost: small.

2. **Who generates the Credential `ExternalSecret`s and `PushSecret`s.** `GenerateCredential`
   is a `RuntimeAdapter` method (R0, adc-mee), but `10` lists the generated PushSecret /
   ExternalSecret dry-run under C12 too. Choice: C13 (package `agent`, bead adc-6yi.2)
   generates both; C12 (`pkg/credentials`) writes the value Secret and tests the store. Why:
   only the adapter returns manifests. Cost to change: moving one file. Comment left on adc-pyd.

3. **Ownership annotations.** `04` §3.7 still lists annotations `console.adc.dev/owner-spec-hash`
   and `console.adc.dev/change-id`, and `07` IT-RAG-24 (revised 2026-12-10) expects
   `owner-spec-hash`; `06` §1.3 (r7, 2026-12-11, authoritative for names per `04` §3.7)
   withdraws both with A-28. Choice: labels only, no annotations. Cost to add them: one
   helper in `kobj` plus goldens.

4. **Where the CRDs for the envtest dry-run live.** `10` §3 asks for one golden / envtest
   stage; nothing names a path for the foreign CRDs. Choice: `pkg/runtime/kagent/kagenttest`
   (C13), fetched at the versions of `platform/versions.yaml` by a script next to them; the CI
   step is F0 bead adc-xq7.3, done in the same PR as adc-6yi.6. C12 may reuse the ESO CRDs
   from there in its own tests or vendor its own copy. Cost to move: small.

## Credential manifests (adc-6yi.2)

5. **How the adapter knows a store is "outside Kubernetes".** `04` §3.5 says: when
   `secrets.storeRef` is not the chart's Kubernetes-backed store. Nothing names the Helm key of
   that store. Choice: adapter setting `agent.Config.KubernetesStore` (kind + name; nil = the
   chart renders none); a Credential's own `source.remoteRef.storeRef` (its store at create
   time) is compared with it, so changing `secrets.storeRef` later does not change existing
   Credentials. For a Kubernetes-backed store no PushSecret is generated and the ExternalSecret
   reads remote key `adc-push-<id>` (G1 SP-15, `06` I-06-8). C5 / C9 fill the setting from the
   chart. Cost to change: one comparison.
6. **ExternalSecret details not fixed by the docs.** `target.creationPolicy: Owner` is written
   explicitly (as in the `06` §9 example, although it is the ESO default); a `valueVersion` of
   0 (field omitted) is written as `force-sync: "1"` (the CRD default); manifests come in the
   order of the consumer namespaces given, then the PushSecret. Cost to change: trivial.

## ModelConfig and prompt library (adc-6yi.3)

7. **Which Model fields go to `ModelConfig.spec` and which to the provider block.** `06` §3.2
   maps `models.commonFields` (`stream`, `defaultHeaders`, `tls.disableVerify`) to `spec.<name>`
   and every other field to `spec.<block>.<name>`. Choice: the adapter takes the names of
   `models.commonFields[]` from the Helm values (`agent.Config.CommonFields`), not a built-in
   list. A stored value that is JSON `null` or `""` counts as "no value" and is not written; a
   field name that would be both a value and an object (`a` and `a.b`) is an error. `stream` is
   written only when set (`06` §3.2 r7 replaces the constant `stream: true` that `04` §3.7
   still mentions). Cost to change: trivial.

## Worker objects (adc-6yi.4)

8. **Include lines and the `06` §9 example.** The worked example (`06` §9.1) shows blank lines
   between the `{{include}}` lines and a `|-` block; `06` §5.1 (Q-48, later) says each item is
   one include line followed by exactly one newline. Choice: §5.1 — `systemPrompt` is the
   include lines each followed by `"\n"`; a test expands the includes with the generated values
   and compares with `prompt.Rendered.Text` byte for byte. Cost to change: one format string.
9. **`adc-worker-<w>` without inline text or generated sections.** `06` §1.2 generates it for
   every Worker with a Runtime Agent; `06` §5.1 always lists it as a data source. Choice: the
   ConfigMap is always generated (maybe with empty `data`), but it is a data source only when an
   include uses it (saves one of kagent's 20 data sources). Cost to change: trivial.
10. **Worker description.** `06` §3.6 maps the Worker `description` to
    `AgentTemplate.spec.description`, but `runtime.WorkerDesired` (`04` §4.2.8) carries no
    description. Choice: until F0 bead adc-xq7.4 adds the field, the default template's
    `description` is kept; then one line in `agent.template`. Cost: trivial.
11. **Default-template alias collision** (`06` §3.6.1 "aliases must not collide") is an error of
    `GenerateWorker`, so a bad Helm default template fails generation instead of producing an
    AgentTemplate kagent rejects. Cost to change: trivial.

## Adapter assembly (adc-6yi.5)

12. **Capabilities values the docs leave open.** `SupportedInjection` is
    `bearer, header, basic, query`: `query` stays while `09` A-56 is open (proposal D-3 of
    `adc-w0t.md` would drop it; then one list entry). `RequestForms` are short texts from
    `06` §7 ("SendMessage with params.configuration.returnImmediately: true", "SendMessage",
    "SendStreamingMessage"). `InboundRewritePath` is `/agents/<runtime-ns>/<runtime-agent>`
    with the configured runtime namespace filled in. The adapter `Config` holds the two
    namespaces once and copies them into the sub-package configurations. Cost to change:
    trivial.
