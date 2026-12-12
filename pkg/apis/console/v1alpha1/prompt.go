package v1alpha1

import metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

// Prompt is a named text (docs/05 §3.5). It has no variables: the text is
// passed through verbatim, including any "{{ }}".
//
// +kubebuilder:object:root=true
// +kubebuilder:resource:shortName=pr,categories=adc
type Prompt struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              PromptSpec `json:"spec"`
}

// PromptSpec is the spec of a Prompt. Default flags: Helm
// defaults.prompt.permissions (FR-011, docs/05 §2.2.1).
type PromptSpec struct {
	CommonSpec `json:",inline"`

	// UTF-8 text (FR-060). Limit 64 KiB (65 536 bytes; docs/00 §18.8),
	// enforced in bytes by the console API (DM-INV-20); the schema bound below
	// is in characters and is a coarse backstop.
	// +required
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=65536
	Text string `json:"text"`
}
