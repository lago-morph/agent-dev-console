package v1alpha1

import metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

// Worker contains its Prompt chain, Model list, Connection list (outbound),
// GitRepository list and Endpoint subscription list (docs/05 §3.6). Only the
// Runtime Agent id <worker>-<model> must be a valid Kubernetes name
// (DM-INV-02).
//
// +kubebuilder:object:root=true
// +kubebuilder:resource:shortName=wk,categories=adc
type Worker struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              WorkerSpec `json:"spec"`
}

// WorkerSpec is the spec of a Worker. Default flags: Helm
// defaults.worker.permissions (FR-011, docs/05 §2.2.1).
type WorkerSpec struct {
	CommonSpec `json:",inline"`

	// Ordered system-prompt chain (FR-062), rendered in order and followed by
	// the system-generated sections (egress endpoints, clone instructions).
	// Each item is followed by a newline (docs/00 §19.6 Q-48).
	// +optional
	SystemPrompt []PromptChainItem `json:"systemPrompt,omitempty"`

	// Zero or more Models (a list, unordered; AS-3); one Runtime Agent per
	// Model, id <worker-name>-<model-name> (FR-071). Each entry carries its
	// own Admin relate flag (docs/00 §20.1, §20.21); the same applies to
	// ConnectionRefs, GitRepositoryRefs and EndpointRefs.
	// +optional
	// +listType=map
	// +listMapKey=id
	ModelRefs []WorkerRef `json:"modelRefs,omitempty"`

	// Outbound Connections (AS-4).
	// +optional
	// +listType=map
	// +listMapKey=id
	ConnectionRefs []WorkerRef `json:"connectionRefs,omitempty"`

	// GitRepositories (AS-5). Only these entries may carry filterTo.
	// +optional
	// +listType=map
	// +listMapKey=id
	GitRepositoryRefs []WorkerRef `json:"gitRepositoryRefs,omitempty"`

	// Endpoint subscriptions (AS-11, FR-177): 0..n Endpoints. Each of the
	// Worker's Runtime Agents is callable at
	// <base-url>/<endpoint>/<runtime-agent-id> on every subscribed, enabled
	// Endpoint side; a path naming a Runtime Agent of a Worker that does not
	// subscribe answers 404 (FR-178, FR-179). Removing a subscription is
	// relate-edit (that entry's adminRelate); adding an Endpoint requires its
	// adminConnect unset for users.
	// +optional
	// +listType=map
	// +listMapKey=id
	EndpointRefs []WorkerRef `json:"endpointRefs,omitempty"`
}

// PromptChainItem is one item of a Worker's system-prompt chain: exactly one
// of promptRef (AS-1) / text (AS-2).
//
// +kubebuilder:validation:XValidation:rule="has(self.promptRef) != has(self.text)",message="exactly one of promptRef or text"
type PromptChainItem struct {
	// +optional
	PromptRef *LocalObjectRef `json:"promptRef,omitempty"`
	// Inline text owned by the Worker (AS-2).
	// +optional
	// +kubebuilder:validation:MinLength=1
	Text *string `json:"text,omitempty"`

	// Admin relate on this chain entry (docs/00 §20.1, §20.17, §20.21): a user
	// cannot remove the entry or change its promptRef / text, but may move it
	// (DM-INV-12).
	RelationLock `json:",inline"`
}

// WorkerRef is a Worker reference to a Model, Connection, GitRepository or
// Endpoint (docs/00 §20.1, §20.21: {id, adminRelate?}).
type WorkerRef struct {
	LocalObjectRef `json:",inline"`
	RelationLock   `json:",inline"`

	// FilterTo is set on gitRepositoryRefs entries only (bead adc-eye.1,
	// owner 2026-12-16; provisional decisions in
	// docs/owner-review/2026-12-14-orch/adc-eye.1.md): a repository path
	// (segments separated by "/", no leading or trailing "/", no "." or
	// ".." segment). When any of the Worker's GitRepositories has one, a
	// webhook delivery to the Worker's Runtime Agents is forwarded only if it
	// announces a newly opened pull request of one of the Worker's
	// GitRepositories that changes a file at or below that repository's
	// FilterTo (a repository without FilterTo matches every pull request of
	// that repository); every other delivery is acknowledged with 202 and not
	// forwarded. Evaluated by the Inbound Auth Proxy (pkg/inbound).
	// +optional
	// +kubebuilder:validation:MaxLength=1024
	FilterTo string `json:"filterTo,omitempty"`
}
