package v1alpha1

import metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

// Connection is an outbound (egress) definition: one or more HTTPS origins,
// each with optional path/method rules and an optional credential of its own
// sent on every request to that origin (docs/00 §31; docs/05 §3.3).
//
// +kubebuilder:object:root=true
// +kubebuilder:resource:shortName=conn,categories=adc
type Connection struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              ConnectionSpec `json:"spec"`
}

// ConnectionSpec is the spec of a Connection. Default flags: Helm
// defaults.connection.permissions (FR-011, docs/05 §2.2.1).
type ConnectionSpec struct {
	CommonSpec `json:",inline"`

	// Outbound (egress) definition (FR-090). Required: a Connection without
	// egress has no effect (UC-4 2b).
	// +required
	Egress EgressSpec `json:"egress"`

	// Legacy, removed by the cleanup bead (adc-2l2.10): the Connection-level
	// credential (AS-7, FR-094; docs/00 §20.5, §20.21), injected on every
	// request to every origin of this Connection. Absent = no credential.
	// Superseded by EgressOrigin.Credential (docs/00 §31); until the cleanup
	// it keeps working unchanged, and a Connection may not use both shapes
	// (decision log adc-2l2.1 item 6).
	// +optional
	Credential *CredentialBinding `json:"credential,omitempty"`
}

// EgressSpec lists the origins of a Connection.
type EgressSpec struct {
	// +kubebuilder:validation:MinItems=1
	// +listType=map
	// +listMapKey=name
	Origins []EgressOrigin `json:"origins"`
}

// EgressOrigin is one external origin (scheme + host + optional port) with
// its rules.
type EgressOrigin struct {
	// Short key, used in the agent-facing egress URL (docs/06 §2.3).
	// +kubebuilder:validation:Pattern=`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`
	Name string `json:"name"`

	// https://host[:port] — no path, query, user-info or wildcard (FR-090).
	// HTTPS only (docs/00 §20.4, FR-205). Unique within the Connection
	// (DM-INV-17).
	// +kubebuilder:validation:Pattern=`^https://[a-z0-9]([-a-z0-9.]*[a-z0-9])?(:[0-9]{1,5})?$`
	Origin string `json:"origin"`

	// Optional (docs/00 §20.5). Empty = default allow: every method on every
	// path of the origin. Non-empty = default deny: a request passes only if
	// it matches a rule. Removing the last rule returns the origin to default
	// allow.
	// +optional
	// +listType=map
	// +listMapKey=id
	Rules []EgressRule `json:"rules,omitempty"`

	// The origin's own credential (AS-7, FR-094; docs/00 §31): injected on
	// every request to this origin. Absent = no credential for this origin.
	// There is no Connection-level default; the same Credential may be picked
	// on several origins (decision log adc-2l2.1 items 1-3).
	// +optional
	Credential *CredentialBinding `json:"credential,omitempty"`
}

// EgressRule allows requests whose path starts with Path (segment-wise
// prefix) and whose method is in Methods (FR-092). Rules only allow and carry
// no credential, so no precedence applies.
//
// +kubebuilder:validation:XValidation:rule="self.path.startsWith('/')",message="path must start with /"
// +kubebuilder:validation:XValidation:rule="self.path == '/' || !self.path.endsWith('/')",message="a path prefix must not end with / (it already covers everything below it)"
type EgressRule struct {
	// Internal rule id (docs/00 §20.5, §20.21; FR-206): unique within the
	// origin, assigned when the rule is created and kept on every later edit;
	// never displayed. Used only to name derived runtime objects (docs/06
	// §3.4).
	// +kubebuilder:validation:Pattern=`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`
	// +kubebuilder:validation:MaxLength=63
	ID string `json:"id"`

	// Path prefix; matches whole path segments: "/repos/acme" matches
	// "/repos/acme" and "/repos/acme/x", not "/repos/acmex". No regex/glob in
	// v1alpha1 (docs/06 §2.3).
	// +kubebuilder:validation:Pattern=`^/[A-Za-z0-9._~!$&'()*+,;=:@%/-]*$`
	Path string `json:"path"`

	// +kubebuilder:validation:MinItems=1
	// +listType=set
	Methods []HTTPMethod `json:"methods"`
}

// HTTPMethod is an HTTP request method of an EgressRule.
//
// +kubebuilder:validation:Enum=GET;HEAD;POST;PUT;PATCH;DELETE;OPTIONS;CONNECT;TRACE
type HTTPMethod string

// CredentialBinding says which credential is injected, where, and in which
// format. It is used once per Connection origin (EgressOrigin.Credential;
// the legacy ConnectionSpec.Credential until the cleanup bead). The
// credential slot is exactly one of credentialRef / secretRef (docs/00
// §19.2); the value is injected exactly as stored (DM-Q-24).
//
// +kubebuilder:validation:XValidation:rule="has(self.credentialRef) != has(self.secretRef)",message="exactly one of credentialRef or secretRef (00 §19.2)"
type CredentialBinding struct {
	// A console Credential (AS-7) ...
	// +optional
	CredentialRef *LocalObjectRef `json:"credentialRef,omitempty"`
	// ... or an unmanaged Secret in the console namespace (docs/05 §2.3).
	// +optional
	SecretRef *SecretKeyRef `json:"secretRef,omitempty"`

	// Where the credential is sent. "query" is offered (docs/09 A-56, owner
	// decision B3): it maps to agentgateway
	// backend.auth.location.queryParameter, which has no prefix (Format must
	// be exactly "{{value}}") and re-encodes the whole client query (SP-19). AWS SigV4 request signing is not a binding option (docs/00
	// §21.9).
	// +kubebuilder:validation:Enum=header;query
	// +kubebuilder:default=header
	In string `json:"in"`

	// Header or query-parameter name.
	// +kubebuilder:default=Authorization
	// +kubebuilder:validation:Pattern=`^[A-Za-z0-9!#$%&'*+.^_|~-]+$`
	Name string `json:"name"`

	// Literal prefix followed by exactly one {{value}} placeholder; nothing
	// after it. Examples: "Bearer {{value}}", "token {{value}}", "{{value}}",
	// "ApiKey {{value}}".
	// +kubebuilder:default="Bearer {{value}}"
	// +kubebuilder:validation:Pattern=`^[^{}]*\{\{value\}\}$`
	Format string `json:"format"`

	// Admin relate on the origin's credential relationship (docs/00 §20.1,
	// §20.21, §31; FR-193): locks this whole block (credential and
	// In/Name/Format) for users; the origin's URL and rules stay governed by
	// adminEdit. Semantics: docs/05 §6.
	RelationLock `json:",inline"`
}
