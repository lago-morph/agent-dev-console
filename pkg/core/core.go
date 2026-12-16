// Package core holds the common types every internal interface uses
// (docs/04 §4.1): the console kinds, object references, permission flags,
// the kind-agnostic Object view, associations, commit ids and the console
// Principal. It has no behaviour and imports no other package of this module.
package core

// Kind is one of the seven console kinds (docs/05 §1.1; Endpoint: docs/05 §3.8).
type Kind string

// The seven console kinds.
const (
	KindWorker        Kind = "Worker"
	KindModel         Kind = "Model"
	KindConnection    Kind = "Connection"
	KindGitRepository Kind = "GitRepository"
	KindPrompt        Kind = "Prompt"
	KindCredential    Kind = "Credential"
	KindEndpoint      Kind = "Endpoint"
)

// ObjectRef names one console object by kind and console name.
type ObjectRef struct {
	Kind Kind
	Name string
}

// Flags are the object permission flags (FR-010), mirrored from
// spec.permissions (docs/05 §2.2). Admin relate is not an object flag: it is
// Association.AdminRelate, one per relationship (docs/00 §20.1, §20.21).
type Flags struct {
	AdminEdit    bool `json:"adminEdit"`
	AdminConnect bool `json:"adminConnect"`
}

// Object is the kind-agnostic view of a console object used by the store,
// policy and API layers. The ObjectStore wraps storage-level objects
// (storage.Object, docs/05 §10.1) into it.
type Object interface {
	Ref() ObjectRef
	Flags() Flags
	// Associations returns the contained references stored on this object (it
	// is always the containing object, docs/00 §13.5, docs/05 §1.3 AS-1…AS-12;
	// AS-8 and AS-10 are withdrawn), in a canonical order. Chain items keep
	// their order.
	Associations() []Association
	DeepCopyObject() Object
}

// Association is a "contains" relation stored on the containing object
// (glossary: Association, Contains relation). Source is the containing object,
// Target the contained object.
type Association struct {
	Source ObjectRef
	// Target is the contained object. It is the zero ObjectRef for an inline
	// chain item (AS-2, not a relation to an object) and for a secretRef
	// credential slot (see Attrs).
	Target ObjectRef
	// Role distinguishes several associations between the same pair:
	// "promptChain[3]", "model", "connection", "gitRepository", "endpoint"
	// (AS-11), "credential.inference" (AS-6), "credential.connection[<origin>]" (AS-7),
	// the GitRepository credential (AS-9), "credential.endpoint" (AS-12).
	//
	// A secretRef slot (docs/00 §19.2) names no console object; changing it is
	// a field change of the containing object (PolicyEngine step 2). It is
	// listed as an Association with zero Target only so that its Admin relate
	// lock is checked (step 4); no adminConnect applies to it (docs/00 §20.1).
	Role string
	// AS is the docs/05 §1.3 relation id (AS-1 … AS-12).
	AS string
	// Attrs are the association attributes whose change counts as relate-edit
	// (FR-020, FR-193): for AS-7 the Connection credential's in/name/format;
	// for AS-9 the GitRepository auth's scheme/username/headerName/format; for
	// an inline chain item (AS-2) Attrs["text"] is its text; for a secretRef
	// credential slot Attrs["secretRef"] is "<name>/<key>". Never: egress
	// origins or rules, the GitRepository url, a Model baseUrl.
	Attrs map[string]string
	// AdminRelate is the relationship's Admin relate flag (docs/00 §20.1,
	// §20.21; FR-017; docs/05 RelationLock / credentialAdminRelate).
	AdminRelate bool
}

// CommitSHA identifies a GitOps repo commit.
type CommitSHA string

// Principal is the authenticated console caller. Callers of Endpoints (webhook
// senders, A2A clients) are never console principals: the Inbound Auth Proxy
// authenticates them according to the Endpoint type.
type Principal struct {
	Subject     string // IdP subject
	Issuer      string
	DisplayName string // for the UI only; never used for authorization
	Role        Role   // admin iff in the admin subject list or the admin group (authz.Authenticator; docs/00 §23, A-23)
}

// Role is the console role of a Principal.
type Role string

// The two console roles.
const (
	RoleUser  Role = "user"
	RoleAdmin Role = "admin"
)

// Manifest is one generated object, serialised for the GitOps repo: one file
// per object under console/generated/<namespace>/<kind-lowercase>/<name>.yaml
// (docs/05 §8.1; docs/04 §3.6, D-Q-44). docs/04 §4.2.8 declares it in package
// runtime; it lives here so that package objectstore (ChangeSet.Generated)
// does not import package runtime and the generator core under pkg/runtime
// can import objectstore.Snapshot (R0 decision, bead adc-mee;
// runtime.Manifest is an alias of this type).
type Manifest struct {
	APIVersion, Kind, Namespace, Name string
	Body                              []byte // canonical YAML
}
