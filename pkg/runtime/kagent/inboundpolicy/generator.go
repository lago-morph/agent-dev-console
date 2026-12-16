// Package inboundpolicy renders the inbound agentgateway policies of the
// kagent Runtime Adapter (docs/04 §4.2.16): a pure library, used only by
// package ingress, for the rules ep-<e> of HTTPRoute <a>-inbound, one rule
// per (Runtime Agent, subscribed Endpoint). The object shapes are those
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
