// Package inboundpolicy holds the InboundPolicyGenerator of the kagent
// Runtime Adapter (docs/04 §4.2.16): a pure library that renders the
// agentgateway policies of the rules ep-<e> of HTTPRoute <a>-inbound, one
// rule per (Runtime Agent, subscribed Endpoint). The object shapes are those
// of docs/06 §6.3–§6.4.
package inboundpolicy

import "k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

// RuleInput describes one ep-<e> rule of HTTPRoute <a>-inbound.
type RuleInput struct {
	RuntimeAgent string // <worker>-<model>
	Worker       string // owner label
	Endpoint     string
	EndpointType string              // open | webhook | bearer-token
	RewritePath  string              // e.g. /agents/<runtime-ns>/review-alpha
	Webhook      *WebhookPolicyInput // webhook only
}

// WebhookPolicyInput comes from the Endpoint's webhook.payload
// (v1alpha1.WebhookPayload: preamble, includeHeaders).
type WebhookPolicyInput struct {
	Preamble       string
	IncludeHeaders []string // never authentication headers (DM-INV-42)
}

// Generated holds the agentgateway objects (docs/06 §6.3, §6.4) as manifests
// for the GitOps commit.
type Generated struct {
	// Rewrite is AgentgatewayPolicy <a>-inbound-rewrite: ":path" = the CEL
	// string literal of RewritePath (drops the path rest and the query). It
	// targets the open / bearer-token rules only (SP-35).
	Rewrite *unstructured.Unstructured
	// Webhook is AgentgatewayPolicy <a>-ep-<e>-webhook, for a webhook rule
	// only.
	Webhook *unstructured.Unstructured
}

// InboundPolicyGenerator renders the inbound agentgateway policies. The
// content of the webhook policy is docs/04 §4.2.16 and docs/06 §6.4; of it,
// the body limit (buffer.request.maxBytes), the handling of non-UTF-8 bodies,
// the answer to a JSON-RPC error and the messageId of a redelivery are open
// owner questions (docs/09 A-51, A-52, A-53, Q-60). The interface does not
// depend on them.
type InboundPolicyGenerator interface {
	// Generate takes the rules of one Runtime Agent, sorted by Endpoint, each
	// with a non-empty RewritePath; webhook rules carry Webhook. The output is
	// deterministic. The preamble and header names are rendered as escaped CEL
	// string literals, never as expression text. Every webhook rule has
	// exactly one webhook policy and is not a target of the rewrite policy;
	// every open / bearer-token rule has one targetRefs entry in the rewrite
	// policy (one transformation per rule). Errors: *errs.ValidationError (not
	// representable as a CEL literal), *errs.UnsupportedError.
	Generate(rules []RuleInput) (Generated, error)
}
