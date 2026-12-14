package agent

// Config is the Helm configuration the agent generator uses (docs/04 §9.1).
type Config struct {
	ConsoleNamespace string // <console-ns>
	RuntimeNamespace string // namespaces.runtime (<runtime-ns>)
	// KubernetesStore is the chart's Kubernetes-backed ESO store; nil when
	// the chart renders none. A Credential whose source.remoteRef.storeRef is
	// this store keeps its value only in Kubernetes (no PushSecret); every
	// other store is outside Kubernetes (docs/04 §3.5; docs/06 §3.1.1).
	KubernetesStore *StoreRef
	// CommonFields are the names of Helm models.commonFields[] (docs/05
	// §3.2.1; docs/00 §19.6 Q-53). A Model field with one of these names
	// goes to ModelConfig.spec, every other field to the provider block.
	CommonFields []string
	// HarnessName is Helm runtime.kagent.harness.name: the one Harness of
	// every Agent (docs/06 §3.6; docs/00 §14.5).
	HarnessName string
	// DefaultTemplateSpec is the spec of the single default AgentTemplate,
	// Helm runtime.kagent.defaultTemplate.spec, as decoded JSON (objects
	// map[string]any, arrays []any). Every generated AgentTemplate starts
	// from a copy of it (docs/06 §3.6.1). nil = empty spec.
	DefaultTemplateSpec map[string]any
}

// StoreRef names an ESO store (kind SecretStore or ClusterSecretStore).
type StoreRef struct{ Kind, Name string }

// Generator generates the objects of package agent. It is safe for
// concurrent use.
type Generator struct {
	cfg Config
}

// New returns a generator.
func New(cfg Config) *Generator { return &Generator{cfg: cfg} }
