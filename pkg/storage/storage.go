package storage

import (
	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/lago-morph/agent-dev-console/pkg/core"
)

// Object is any logical console object (Worker, Model, ...) as the storage
// layer sees it (docs/05 §10.1): the console kind, the stable id, the console
// name, the schema version, and the docs/05 §3 spec. The ObjectStore wraps it
// into core.Object.
type Object interface {
	GetKind() core.Kind
	GetID() string
	GetName() string
	GetSchemaVersion() string
	GetAnnotations() map[string]string
	// SpecAny returns the <Kind>Spec value of package v1alpha1.
	SpecAny() any
}

// ObjectCodec converts between the logical object and its stored
// representation in a git file. There is one codec per backend; it is pure
// (no I/O).
//
// docs/05 §10.1 also lists Schema(kind, schemaVersion) (*jsonschema.Schema,
// error). It is not declared here: its return type fixes a JSON Schema
// library, which the docs leave open (docs/04 §2: "santhosh-tekuri/jsonschema
// (or equivalent)"). Question on bead adc-zrd.
type ObjectCodec interface {
	// Path is the git file of (kind, id), identical for all backends:
	// <gitops.path>/<kind-plural-lowercase>/<object-id>.yaml (docs/05 §8.1).
	Path(kind core.Kind, id string) string
	// Encode returns the canonical manifest bytes to commit (configmap
	// backend: the docs/05 §2.0 envelope with the single key spec.yaml; never
	// status). obj has passed validation. The output is byte-identical for
	// equal input (docs/05 §8.1). Errors: *errs.ValidationError.
	Encode(obj Object) ([]byte, error)
	// Decode parses a git file into a logical object with defaults applied
	// (FR-011 flag defaults). Errors: *errs.ValidationError with code
	// EnvelopeInvalid, UnsupportedSchemaVersion or InvalidSpec.
	Decode(manifest []byte) (Object, error)
	// SupportedSchemaVersions lists the readable versions of a kind; the last
	// one is written.
	SupportedSchemaVersions(kind core.Kind) []string
}

// BackendCapabilities says what a storage backend does by itself.
type BackendCapabilities struct {
	ServerSideSchemaValidation bool // CRD / kro / XRD: true; configmap: false
	PerKindRBAC                bool
	// ComposesRuntimeObjects: compositions (kro / crossplane) produce runtime
	// objects; the Runtime Adapter then skips the per-object mappings they own.
	ComposesRuntimeObjects bool
}

// StorageBackend bundles the codec with the backend's capabilities. It is
// selected from Helm storage.backend ("configmap" in the MVP) only to choose
// the codec: the console reads console objects only from git (docs/04
// §4.2.5).
type StorageBackend interface {
	// Name is "configmap" | "crd" | "kro" | "crossplane".
	Name() string
	Codec() ObjectCodec
	Capabilities() BackendCapabilities
	// RequiredClusterObjects lists the cluster objects this backend needs
	// (e.g. CRDs, RGDs, XRDs). Helm renders them; the backend declares them.
	RequiredClusterObjects() []schema.GroupVersionKind
}
