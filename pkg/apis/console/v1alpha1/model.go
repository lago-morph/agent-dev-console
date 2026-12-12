package v1alpha1

import (
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// Model is an inference endpoint + provider model + the model-specific fields
// the runtime supports for that provider + an inference credential (docs/05
// §3.2). Model names are free-form.
//
// +kubebuilder:object:root=true
// +kubebuilder:resource:shortName=mdl,categories=adc
// +kubebuilder:printcolumn:name="Provider",type=string,JSONPath=`.spec.provider`
// +kubebuilder:printcolumn:name="Model ID",type=string,JSONPath=`.spec.modelId`
type Model struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              ModelSpec `json:"spec"`
}

// ModelProvider is the inference provider of a Model (docs/00 §19.4). The MVP
// supports anthropic only (docs/00 §21.7, §21.8), enforced by DM-INV-41
// through the configured providers; bedrock and openai are post-MVP and stay
// in the enum.
//
// +kubebuilder:validation:Enum=anthropic;bedrock;openai
type ModelProvider string

// The Model providers.
const (
	ModelProviderAnthropic ModelProvider = "anthropic"
	ModelProviderBedrock   ModelProvider = "bedrock"
	ModelProviderOpenAI    ModelProvider = "openai"
)

// ModelSpec is the spec of a Model. Default flags: Helm
// defaults.model.permissions (FR-011, docs/05 §2.2.1).
//
// +kubebuilder:validation:XValidation:rule="has(self.credentialRef) != has(self.secretRef)",message="exactly one of credentialRef or secretRef is required (A-30, 00 §19.2)"
type ModelSpec struct {
	CommonSpec `json:",inline"`

	// +required
	Provider ModelProvider `json:"provider"`

	// Provider model identifier, e.g. claude-haiku-5-5; one of
	// models.providers.<provider>.models (DM-INV-41).
	// +required
	ModelID string `json:"modelId"`

	// API endpoint (URL including path) the runtime calls for inference
	// (A-30). Required. HTTPS only (docs/00 §20.4).
	// +required
	// +kubebuilder:validation:Pattern=`^https://\S+$`
	BaseURL string `json:"baseUrl"`

	// Inference credential: a console Credential (AS-6; type api-key or
	// bearer-token, DM-INV-14) ...
	// +optional
	CredentialRef *LocalObjectRef `json:"credentialRef,omitempty"`
	// ... or an unmanaged Secret in the runtime namespace (docs/05 §2.3).
	// +optional
	SecretRef *SecretKeyRef `json:"secretRef,omitempty"`

	// Admin relate on the credential relationship (docs/00 §20.1, §20.21;
	// FR-193): locks credentialRef / secretRef for users; baseUrl and fields
	// stay governed by adminEdit. Absent = unset. Semantics: docs/05 §6,
	// DM-INV-12.
	// +optional
	CredentialAdminRelate *bool `json:"credentialAdminRelate,omitempty"`

	// Model-specific field values, keyed by the field name of the Helm field
	// definition (docs/05 §3.2.1). Only non-empty values are stored. Value
	// types follow the definition: string, integer, decimal (stored as string,
	// e.g. "0.2"), boolean, enum (string), json (object).
	// +optional
	Fields map[string]apiextensionsv1.JSON `json:"fields,omitempty"`
}
