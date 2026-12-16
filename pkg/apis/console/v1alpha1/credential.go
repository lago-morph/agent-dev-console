package v1alpha1

import metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

// Credential is a console-managed secret value plus metadata (docs/05 §3.1).
// The value is never a field of any console kind and never in git (FR-041);
// the object holds only where the console keeps the value.
//
// +kubebuilder:object:root=true
// +kubebuilder:resource:shortName=cred,categories=adc
// +kubebuilder:printcolumn:name="Type",type=string,JSONPath=`.spec.type`
type Credential struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              CredentialSpec `json:"spec"`
}

// CredentialType is the type of a Credential. Every type has the one value
// property "value" (docs/05 §3.1).
//
// +kubebuilder:validation:Enum=api-key;bearer-token;webhook-shared-secret;generic
type CredentialType string

// The Credential types.
const (
	CredentialTypeAPIKey              CredentialType = "api-key"
	CredentialTypeBearerToken         CredentialType = "bearer-token"
	CredentialTypeWebhookSharedSecret CredentialType = "webhook-shared-secret"
	CredentialTypeGeneric             CredentialType = "generic"
)

// CredentialSpec is the spec of a Credential. Default flags: Helm
// defaults.credential.permissions (FR-011, docs/05 §2.2.1).
//
// +kubebuilder:validation:XValidation:rule="self.type == oldSelf.type",message="type is immutable"
// +kubebuilder:validation:XValidation:rule="self.source == oldSelf.source",message="source is set by the console and immutable"
type CredentialSpec struct {
	CommonSpec `json:",inline"`

	// +required
	Type CredentialType `json:"type"`

	// Where the console keeps the value. Set by the console on create, immutable.
	// +required
	Source CredentialSource `json:"source"`

	// Counter incremented by the console API on every value write. It is the
	// only git change a value write produces; the adapter uses it to make every
	// consumer namespace re-read the value (docs/06 §3.1).
	// +kubebuilder:default=1
	// +kubebuilder:validation:Minimum=1
	ValueVersion int64 `json:"valueVersion,omitempty"`
}

// CredentialSource says where the value of a Credential is kept. Every
// Credential is console-managed (docs/00 §19.2).
type CredentialSource struct {
	// +required
	RemoteRef CredentialRemoteRef `json:"remoteRef"`
}

// CredentialRemoteRef names the entry of a Credential in the secret store.
type CredentialRemoteRef struct {
	// ESO store holding the value: the Helm value secrets.storeRef at create
	// time. A Kubernetes-backed store keeps the value only in Kubernetes; any
	// other store is "outside Kubernetes" and gets the value pushed by ESO
	// (docs/06 §3.1.1).
	// +required
	StoreRef SecretStoreRef `json:"storeRef"`

	// Key of the entry in the store: "<secrets.remoteKeyPrefix><id>" (the
	// prefix holds the whole key path). The only property is
	// "value". The entry belongs to this Credential alone (DM-INV-24).
	// +required
	Key string `json:"key"`
}

// SecretStoreRef names an ESO store.
type SecretStoreRef struct {
	// +kubebuilder:validation:Enum=SecretStore;ClusterSecretStore
	Kind string `json:"kind"`
	Name string `json:"name"`
}
