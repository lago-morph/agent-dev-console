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
