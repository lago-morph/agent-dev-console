package v1alpha1

import metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

// Endpoint is the console kind for inbound calls into Runtime Agents (docs/05
// §3.8; FR-170…FR-187). Its URL per enabled side is
// <base-url>/<endpoint-name>/<runtime-agent-id> (derived, never stored); the
// served invocation modes are derived from the type, never stored.
//
// +kubebuilder:object:root=true
// +kubebuilder:resource:shortName=ep,categories=adc
// +kubebuilder:printcolumn:name="Type",type=string,JSONPath=`.spec.type`
// +kubebuilder:printcolumn:name="Internal",type=boolean,JSONPath=`.spec.internal`
// +kubebuilder:printcolumn:name="External",type=boolean,JSONPath=`.spec.external`
// +kubebuilder:validation:XValidation:rule="!(self.metadata.name in ['healthz','livez','readyz','metrics'])",message="name is reserved by the Inbound Auth Proxy (FR-171; A-11 (c), accepted 2026-12-10 r6)"
type Endpoint struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              EndpointSpec `json:"spec"`
}

// EndpointType is the authentication type of an Endpoint: open (none),
// webhook (Standard Webhooks v1, GitHub X-Hub-Signature-256 or Bitbucket
// X-Hub-Signature sha256 signature;
// async only), bearer-token (Authorization: Bearer <token>).
//
// +kubebuilder:validation:Enum=open;webhook;bearer-token
type EndpointType string

// The Endpoint types.
const (
	EndpointTypeOpen        EndpointType = "open"
	EndpointTypeWebhook     EndpointType = "webhook"
	EndpointTypeBearerToken EndpointType = "bearer-token"
)

// EndpointSpec is the spec of an Endpoint. Default flags: Helm
// defaults.endpoint.permissions (FR-011, docs/05 §2.2.1).
//
// +kubebuilder:validation:XValidation:rule="self.type == 'open' ? !has(self.credentialRef) && !has(self.secretRef) : has(self.credentialRef) != has(self.secretRef)",message="webhook and bearer-token need exactly one of credentialRef or secretRef; open has neither (FR-170, FR-173, 00 §19.2)"
// +kubebuilder:validation:XValidation:rule="self.type == 'webhook' || !has(self.webhook)",message="webhook settings apply only to type webhook"
type EndpointSpec struct {
	CommonSpec `json:",inline"`

	// Authentication type; determines the served invocation modes (FR-172,
	// FR-186). Mutable (an update governed by adminEdit); the credentialRef
	// must match the new type in the same save (DM-INV-34).
	// +required
	Type EndpointType `json:"type"`

	// Credential holding the shared secret (webhook; type
	// webhook-shared-secret) or the token (bearer-token; type bearer-token)
	// (DM-INV-33/34). Contained association AS-12: changes governed by
	// CredentialAdminRelate below; referencing requires the Credential's
	// adminConnect unset for users (FR-184). Selected from existing
	// Credentials only (docs/00 §18.7).
	// +optional
	CredentialRef *LocalObjectRef `json:"credentialRef,omitempty"`
	// ... or an unmanaged Secret in the console namespace holding the shared
	// secret / token (docs/00 §19.2; docs/05 §2.3).
	// +optional
	SecretRef *SecretKeyRef `json:"secretRef,omitempty"`

	// Admin relate on the credential relationship (docs/00 §20.1, §20.21;
	// FR-193): locks credentialRef / secretRef for users; type, sides and
	// other fields stay governed by adminEdit. Absent = unset. Semantics:
	// docs/05 §6, DM-INV-12.
	// +optional
	CredentialAdminRelate *bool `json:"credentialAdminRelate,omitempty"`

	// Side flags (FR-174). internal: exposed under the internal base URL;
	// external: exposed under the external base URL. Neither = disabled. Both
	// are required in spec.yaml and written explicitly on create from Helm
	// defaults.endpoint.internal / .external (docs/00 §18.6). They are not
	// permission flags.
	// +required
	Internal bool `json:"internal"`
	// +required
	External bool `json:"external"`

	// webhook only: how the delivery becomes the input message of the async
	// A2A 1.0 SendMessage built on the inbound path (by agentgateway, docs/06
	// §6.4; the proxy only authenticates). The signature format is fixed and
	// has no settings. Absent on a webhook Endpoint = the defaults of
	// WebhookEndpointSpec.
	// +optional
	Webhook *WebhookEndpointSpec `json:"webhook,omitempty"`
}

// WebhookEndpointSpec holds the settings of a webhook Endpoint.
type WebhookEndpointSpec struct {
	// Optional link to the configuration page on the external system, used as
	// a reminder link on rotation (FR-170, UC-14 step 4).
	// +optional
	// +kubebuilder:validation:Pattern=`^https://\S+$`
	ExternalConfigURL string `json:"externalConfigUrl,omitempty"`

	// How the delivery becomes the A2A input message (UC-10 step 3).
	// +optional
	Payload WebhookPayload `json:"payload,omitempty"`
}

// WebhookPayload says how a webhook delivery becomes the A2A input message.
// includeHeaders never copies authentication material (A-05).
//
// +kubebuilder:validation:XValidation:rule="!has(self.includeHeaders) || self.includeHeaders.all(h, !(h.lowerAscii() in ['authorization','cookie','proxy-authorization','webhook-signature','x-hub-signature-256','x-hub-signature']))",message="Authorization, Cookie and signature headers cannot be copied into the message (A-05)"
type WebhookPayload struct {
	// Request headers copied into the input message (e.g. X-GitHub-Event).
	// Never the Authorization or Cookie headers nor the signature headers
	// webhook-signature, X-Hub-Signature-256 and X-Hub-Signature (Bitbucket;
	// bead adc-eye.1) (CEL above; DM-INV-42).
	// +optional
	IncludeHeaders []string `json:"includeHeaders,omitempty"`
	// Text placed before the webhook payload in the message the agent receives
	// (plain text; no templating).
	// +optional
	Preamble string `json:"preamble,omitempty"`
}
