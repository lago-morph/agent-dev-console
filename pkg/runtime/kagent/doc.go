// Package kagent is the Runtime Adapter (C7 in docs/04 §3.7; field level
// output: docs/06). kagent is the only runtime (docs/00 §32); this package
// tree is the only one that may import kagent or agentgateway Go modules, and
// the console core reaches it only through runtime.RuntimeAdapter and
// runtime.SessionReader, so it is tested with fakes.
//
// Layout (decided in bead adc-w4m; docs/owner-review/2026-12-14-orch/adc-6yi.md):
//
//   - package kagent (this package, epic C13): the runtime.RuntimeAdapter
//     implementation. It holds the Helm configuration, Capabilities and
//     PlatformTemplate and composes the generators of the sub-packages:
//     GenerateCredential, GenerateModel and GeneratePrompt call package
//     agent; GenerateConnection calls package egress; GenerateEndpoint and
//     GenerateInbound call package ingress; GenerateWorker returns the
//     manifests of agent, then egress, then ingress for the same
//     WorkerDesired.
//   - kobj (C13): shared helpers for every sub-package: ownership labels
//     (docs/06 §1.3) and the canonical serialisation of a generated object
//     into a core.Manifest. The other adapter epics may add files to it; a
//     change to an existing file is agreed on bead adc-6yi first.
//   - agent (C13): ModelConfig, prompt-library ConfigMaps, Credential
//     ExternalSecrets / PushSecrets, and per Worker the Agent, the merged
//     AgentTemplate and the ConfigMap adc-worker-<w> (docs/06 §3.1-§3.3,
//     §3.6, §5.1).
//   - egress (C14): Connection and GitRepository objects (the Service
//     <gw>-<c> and the agentgateway backends, routes and credential
//     policies, docs/06 §2.3, §3.4, §3.5) and, per Runtime Agent with
//     egress, the EgressPolicy <a>-egress (docs/06 §4). Interim until kagent
//     EgressPolicy filters paths itself (owner decision A6).
//   - ingress (C15): the side routes adc-ep-<e>-<side>, the per Runtime Agent
//     inbound route <a>-inbound with its policies, and the routing table
//     ConfigMap (docs/06 §6.2-§6.5). The agentgateway inbound policies are
//     rendered by package inboundpolicy (C15), used only by ingress.
//
// Every sub-package keeps its golden files in its own testdata directory.
package kagent
