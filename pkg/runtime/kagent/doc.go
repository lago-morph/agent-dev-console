// Package kagent is the Runtime Adapter (C7 in docs/04 §3.7; field level
// output: docs/06). kagent is the only runtime (docs/00 §32); this package
// tree is the only one that may import kagent or agentgateway Go modules, and
// the console core reaches it only through runtime.RuntimeAdapter and
// runtime.SessionReader, so it is tested with fakes.
//
// The adapter is the part that reconciles console objects with kagent
// objects (docs/00 §34; ADR-016, adc-eye.19): it generates only the kagent
// objects and the agentgateway objects that wire kagent agents. Code used by
// other backends lives outside it: the ownership labels and the canonical
// serialisation of a generated object (pkg/manifest), the Credential
// ExternalSecrets / PushSecrets (secret-store point, pkg/secretstore/eso),
// the side routes adc-ep-<e>-<side> (ingress point, pkg/ingress/gatewayapi)
// and the routing table ConfigMap adc-inbound-routes (generator core,
// pkg/runtime/generator); all wired in cmd/adc-console/compose.go
// (docs/04 §4.4).
//
// Layout (decided in bead adc-w4m; docs/owner-review/2026-12-14-orch/adc-6yi.md;
// revised by adc-eye.19):
//
//   - package kagent (this package, epic C13): the runtime.RuntimeAdapter
//     implementation. It holds the Helm configuration, Capabilities and
//     PlatformTemplate and composes the generators of the sub-packages:
//     GenerateModel and GeneratePrompt call package agent;
//     GenerateConnection calls package egress; GenerateEndpoint calls
//     package inbound (the webhook policies); GenerateWorker returns the
//     manifests of agent, then egress, then inbound for the same
//     WorkerDesired.
//   - agent (C13): ModelConfig, prompt-library ConfigMaps, and per Worker
//     the Agent, the merged AgentTemplate and the ConfigMap adc-worker-<w>
//     (docs/06 §3.2, §3.3, §3.6, §5.1).
//   - egress (C14): Connection and GitRepository objects (the Service
//     <gw>-<c> and the agentgateway backends, routes and credential
//     policies, docs/06 §2.3, §3.4, §3.5) and, per Runtime Agent with
//     egress, the EgressPolicy <a>-egress (docs/06 §4). Interim until kagent
//     EgressPolicy filters paths itself (owner decision A6).
//   - inbound (C15): the per Runtime Agent inbound route <a>-inbound with
//     its rewrite policy and the webhook policies of an Endpoint (docs/06
//     §6.3-§6.4).
//   - sessions (C13): the runtime.SessionReader over the kagent API.
//
// Every sub-package keeps its golden files in its own testdata directory.
package kagent
