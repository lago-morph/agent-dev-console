package configmap

import (
	"fmt"
	"path"
	"regexp"

	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/storage"
)

// Envelope keys (docs/05 §2.0).
const (
	LabelManaged      = "console.adc.dev/managed"
	LabelKind         = "console.adc.dev/kind"
	LabelID           = "console.adc.dev/id"
	LabelName         = "console.adc.dev/name"
	AnnotationKind    = "console.adc.dev/kind"
	AnnotationVersion = "console.adc.dev/schema-version"
	DataKey           = "spec.yaml"
)

// idRE is the stable id: a lowercase UUID (docs/05 §2.0).
var idRE = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// Options configure the backend.
type Options struct {
	// GitOpsPath is the Helm value gitops.path (default "console/").
	GitOpsPath string
	// Namespace is the console namespace every object ConfigMap is in
	// (docs/00 §19.5).
	Namespace string
	// Flags are the configured per-kind permission defaults (Helm
	// defaults.<kind>.permissions, docs/05 §2.2.1). Decode fills a flag a
	// manifest lacks from them (A-43, DM-Q-23). Every kind must be present.
	Flags map[core.Kind]core.Flags
}

// Backend is the MVP storage backend: console objects as ConfigMaps.
type Backend struct{ codec *Codec }

// New returns the configmap backend. It fails if an option is missing.
func New(o Options) (*Backend, error) {
	if o.Namespace == "" {
		return nil, fmt.Errorf("configmap backend: console namespace is empty")
	}
	for _, k := range storage.Kinds {
		if _, ok := o.Flags[k]; !ok {
			return nil, fmt.Errorf("configmap backend: no permission defaults for kind %s (defaults.%s.permissions)", k, storage.KindLower(k))
		}
	}
	if o.GitOpsPath == "" {
		o.GitOpsPath = "console/"
	}
	flags := make(map[core.Kind]core.Flags, len(o.Flags))
	for k, f := range o.Flags {
		flags[k] = f
	}
	o.Flags = flags
	return &Backend{codec: &Codec{opts: o}}, nil
}

// Name implements storage.StorageBackend.
func (b *Backend) Name() string { return "configmap" }

// Codec implements storage.StorageBackend.
func (b *Backend) Codec() storage.ObjectCodec { return b.codec }

// Capabilities implements storage.StorageBackend: validation is the console
// API's (docs/05 §10.1).
func (b *Backend) Capabilities() storage.BackendCapabilities {
	return storage.BackendCapabilities{}
}

// RequiredClusterObjects implements storage.StorageBackend: ConfigMaps need
// nothing.
func (b *Backend) RequiredClusterObjects() []schema.GroupVersionKind { return nil }

// Codec is the ObjectCodec of the configmap backend (docs/05 §2.0, §8.1).
// It is pure and safe for concurrent use.
type Codec struct{ opts Options }

// Path implements storage.ObjectCodec: <gitops.path>/<kind-plural>/<id>.yaml.
func (c *Codec) Path(kind core.Kind, id string) string {
	return path.Join(c.opts.GitOpsPath, storage.KindPlural(kind), id+".yaml")
}

// SupportedSchemaVersions implements storage.ObjectCodec.
func (c *Codec) SupportedSchemaVersions(kind core.Kind) []string {
	if !storage.IsKind(kind) {
		return nil
	}
	return []string{storage.SchemaV1Alpha1}
}

var (
	_ storage.StorageBackend = (*Backend)(nil)
	_ storage.ObjectCodec    = (*Codec)(nil)
)
