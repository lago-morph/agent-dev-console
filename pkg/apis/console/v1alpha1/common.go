package v1alpha1

// Permissions holds the two per-resource permission flags (FR-010). Only an
// admin may change them (FR-010, DM-INV-10). Kind-specific defaults come from
// the Helm values (defaults.<kind>.permissions, docs/05 §2.2.1) and are
// applied by the console API on create; none is hard-coded in the schema.
// Admin relate is not here: it is a flag on each relation (RelationLock).
type Permissions struct {
	// +optional
	AdminEdit *bool `json:"adminEdit,omitempty"`
	// +optional
	AdminConnect *bool `json:"adminConnect,omitempty"`
}

// RelationLock is embedded in every stored relation that carries Admin relate
// (docs/00 §20.1, §20.21; FR-017): Worker systemPrompt[] items and
// modelRefs[], connectionRefs[], gitRepositoryRefs[], endpointRefs[] entries;
// Connection spec.egress.origins[].credential (and the legacy
// spec.credential until the cleanup bead). GitRepository spec.auth, Model
// and Endpoint store the same flag as a field of their own (adminRelate,
// credentialAdminRelate). Absent = unset; it is written only when true; only
// an admin may set or clear it (DM-INV-10, DM-INV-12); there is no Helm
// default (docs/05 §2.2.1).
type RelationLock struct {
	// +optional
	AdminRelate *bool `json:"adminRelate,omitempty"`
}

// CommonSpec is embedded (inline) in every console kind's spec.
type CommonSpec struct {
	// Human-readable description (FR-033).
	// +optional
	Description string `json:"description,omitempty"`

	// Permission flags (FR-010). Defaults per kind come from Helm
	// defaults.<kind>.permissions (FR-011, docs/05 §2.2.1).
	// +optional
	Permissions Permissions `json:"permissions,omitempty"`
}

// LocalObjectRef references another console object of a fixed kind by its
// stable id (docs/00 §19.6 Q-47): relations use the id, not the name, so a
// rename changes no reference. The console API and UI accept and show names;
// the console maps names to ids when storing and ids to names when reading.
type LocalObjectRef struct {
	// +kubebuilder:validation:Pattern=`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`
	ID string `json:"id"`
}

// SecretKeyRef names one key of an unmanaged Kubernetes Secret (docs/00
// §19.2). The console does not create, read, change or delete that Secret; it
// only writes the reference into the generated runtime objects. The Secret
// lives in its consumer's namespace (docs/06 §3.1): Model → the runtime
// namespace; Connection / GitRepository credential and Endpoint → the console
// namespace. It holds the value exactly as it is to be injected.
//
// A credential slot is a pair of sibling fields credentialRef / secretRef with
// the rule "exactly one of" (or "neither" where no credential is allowed,
// Endpoint type open); docs/05 §2.3.
type SecretKeyRef struct {
	// Kubernetes Secret name (DNS subdomain).
	// +kubebuilder:validation:Pattern=`^[a-z0-9]([-a-z0-9.]*[a-z0-9])?$`
	// +kubebuilder:validation:MaxLength=253
	Name string `json:"name"`
	// Key inside the Secret (Kubernetes Secret key syntax).
	// +kubebuilder:validation:Pattern=`^[-._a-zA-Z0-9]+$`
	// +kubebuilder:validation:MaxLength=253
	Key string `json:"key"`
}

// LabelID is the label that carries an object's stable id (docs/05 §2.0,
// DM-INV-43). Whoever builds a v1alpha1 root object from a stored object
// (ObjectCodec, generator core) sets it in ObjectMeta.Labels, so that
// consumers of the v1alpha1 types (e.g. the Runtime Adapter naming PushSecret
// adc-push-<id>) read the id from there (provisional R0 decision, bead
// adc-mee).
const LabelID = "console.adc.dev/id"
