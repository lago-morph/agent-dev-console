package storage

import (
	"strings"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/core"
)

// SchemaV1Alpha1 is the only schema version of the MVP (docs/05 §10.2).
const SchemaV1Alpha1 = "v1alpha1"

// Kinds are the seven console kinds in a fixed order (docs/05 §1.1).
var Kinds = []core.Kind{
	core.KindWorker, core.KindModel, core.KindConnection, core.KindGitRepository,
	core.KindPrompt, core.KindCredential, core.KindEndpoint,
}

// KindLower is the lowercase kind used in the envelope label, the ConfigMap
// name prefix and the Helm defaults key (docs/05 §2.0, §2.2.1).
func KindLower(k core.Kind) string { return strings.ToLower(string(k)) }

// KindPlural is the directory of a kind under gitops.path (docs/05 §8.1).
func KindPlural(k core.Kind) string {
	if k == core.KindGitRepository {
		return "gitrepositories"
	}
	return KindLower(k) + "s"
}

// KindFromLower maps the lowercase kind back to the kind.
func KindFromLower(s string) (core.Kind, bool) {
	for _, k := range Kinds {
		if KindLower(k) == s {
			return k, true
		}
	}
	return "", false
}

// IsKind reports whether k is one of the seven kinds.
func IsKind(k core.Kind) bool {
	for _, x := range Kinds {
		if x == k {
			return true
		}
	}
	return false
}

// NewSpec returns a pointer to a zero v1alpha1 <Kind>Spec, or nil for an
// unknown kind.
func NewSpec(k core.Kind) any {
	switch k {
	case core.KindWorker:
		return &v1alpha1.WorkerSpec{}
	case core.KindModel:
		return &v1alpha1.ModelSpec{}
	case core.KindConnection:
		return &v1alpha1.ConnectionSpec{}
	case core.KindGitRepository:
		return &v1alpha1.GitRepositorySpec{}
	case core.KindPrompt:
		return &v1alpha1.PromptSpec{}
	case core.KindCredential:
		return &v1alpha1.CredentialSpec{}
	case core.KindEndpoint:
		return &v1alpha1.EndpointSpec{}
	}
	return nil
}

// Record is the backend-neutral logical console object (docs/05 §10.1): what
// every ObjectCodec decodes to and what callers pass to Encode. Spec is a
// pointer to the v1alpha1 <Kind>Spec of Kind (see NewSpec).
type Record struct {
	Kind core.Kind
	// ID is the stable id: a lowercase UUID, immutable (DM-INV-43).
	ID string
	// Name is the console name (DNS label); it may change (rename).
	Name string
	// SchemaVersion is the version the object was read with; Encode always
	// writes the last supported version.
	SchemaVersion string
	// Annotations are the envelope annotations of a decoded object
	// (console.adc.dev/kind, console.adc.dev/schema-version). They are
	// informational: Encode writes the envelope from Kind and the codec's
	// schema version, not from this map.
	Annotations map[string]string
	Spec        any
}

// GetKind implements Object.
func (r *Record) GetKind() core.Kind { return r.Kind }

// GetID implements Object.
func (r *Record) GetID() string { return r.ID }

// GetName implements Object.
func (r *Record) GetName() string { return r.Name }

// GetSchemaVersion implements Object.
func (r *Record) GetSchemaVersion() string { return r.SchemaVersion }

// GetAnnotations implements Object.
func (r *Record) GetAnnotations() map[string]string { return r.Annotations }

// SpecAny implements Object.
func (r *Record) SpecAny() any { return r.Spec }

var _ Object = (*Record)(nil)
