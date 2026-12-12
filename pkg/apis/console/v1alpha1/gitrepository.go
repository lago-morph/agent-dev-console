package v1alpha1

import metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

// GitRepository is a kind of Connection with exactly one remote (docs/05
// §3.4; docs/00 §20.6–§20.12): its spec holds the remote URL and an optional
// auth. Its egress is derived from the URL and never stored; the clone
// location is <gitRepositories.cloneRoot>/<name>.
//
// +kubebuilder:object:root=true
// +kubebuilder:resource:shortName=gitrepo,categories=adc
// +kubebuilder:printcolumn:name="URL",type=string,JSONPath=`.spec.url`
type GitRepository struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              GitRepositorySpec `json:"spec"`
}

// GitRepositorySpec is the spec of a GitRepository: url + optional auth only.
// Default flags: Helm defaults.gitrepository.permissions (FR-011, docs/05
// §2.2.1).
type GitRepositorySpec struct {
	CommonSpec `json:",inline"`

	// The one remote URL: https, host[:port], path of >= 1 segment; no
	// userinfo, query, fragment or trailing "/"; ".git" optional (DM-INV-19;
	// docs/00 §20.4, §20.8). Its origin and path give the derived egress (GET,
	// POST under the path, segment-wise prefix; docs/00 §20.7, §20.11).
	// +required
	// +kubebuilder:validation:Pattern=`^https://[a-z0-9.-]+(:[0-9]{1,5})?(/[A-Za-z0-9._~-]+)+$`
	URL string `json:"url"`

	// The GitRepository's one credential and how it is sent (AS-9; DM-INV-45;
	// docs/00 §20.12). Absent = no credential (e.g. a public repository).
	// +optional
	Auth *GitAuth `json:"auth,omitempty"`
}

// GitAuth is the credential of a GitRepository and its scheme (docs/00
// §20.12, §20.21).
//
// +kubebuilder:validation:XValidation:rule="has(self.credentialRef) != has(self.secretRef)",message="exactly one of credentialRef or secretRef (00 §19.2)"
// +kubebuilder:validation:XValidation:rule="(self.scheme == 'basic') == has(self.username)",message="username is set iff scheme is basic"
// +kubebuilder:validation:XValidation:rule="(self.scheme == 'header') == has(self.headerName)",message="headerName is set iff scheme is header"
// +kubebuilder:validation:XValidation:rule="!has(self.format) || self.scheme == 'header'",message="format only for scheme header"
type GitAuth struct {
	// A console Credential (AS-9) ...
	// +optional
	CredentialRef *LocalObjectRef `json:"credentialRef,omitempty"`
	// ... or an unmanaged Secret in the console namespace (docs/05 §2.3).
	// +optional
	SecretRef *SecretKeyRef `json:"secretRef,omitempty"`

	// bearer: "Authorization: Bearer <value>"; basic: "Authorization: Basic
	// base64(<username>:<value>)", built by the egress path (SP-39); header:
	// "<headerName>: <format>" with {{value}} replaced by the stored value.
	// +required
	// +kubebuilder:validation:Enum=basic;bearer;header
	Scheme string `json:"scheme"`

	// Basic only. No ":" (it separates username and token). E.g.
	// x-access-token (GitHub), oauth2 (GitLab), x-token-auth (Bitbucket Cloud)
	// — UI hint only, never auto-filled.
	// +optional
	// +kubebuilder:validation:Pattern=`^[^:\s]+$`
	Username string `json:"username,omitempty"`

	// Header only. E.g. PRIVATE-TOKEN.
	// +optional
	// +kubebuilder:validation:Pattern=`^[A-Za-z0-9!#$%&'*+.^_|~-]+$`
	HeaderName string `json:"headerName,omitempty"`

	// Header only; literal prefix + exactly one {{value}}; absent = "{{value}}".
	// +optional
	// +kubebuilder:validation:Pattern=`^[^{}]*\{\{value\}\}$`
	Format string `json:"format,omitempty"`

	// Admin relate on this credential relationship (docs/00 §20.1, §20.21):
	// locks only auth (which credential and how it is sent); url stays
	// editable. For a user, credentialRef / secretRef, scheme, username,
	// headerName and format cannot be changed and auth cannot be removed
	// (FR-017, FR-193; DM-INV-12); only an admin may set or clear this flag
	// (DM-INV-10). Absent = unset. Same as RelationLock.
	// +optional
	AdminRelate *bool `json:"adminRelate,omitempty"`
}
