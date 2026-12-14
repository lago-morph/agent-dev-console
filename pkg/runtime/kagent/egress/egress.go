package egress

import (
	"context"
	"errors"

	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/credentials"
	"github.com/lago-morph/agent-dev-console/pkg/runtime"
	"github.com/lago-morph/agent-dev-console/pkg/runtime/kagent/kobj"
)

// Config is the Helm configuration the egress generator uses (docs/04 §9.1
// runtime.egressGateway.*, secrets.*). Empty fields with a Helm default get
// that default in New.
type Config struct {
	ConsoleNamespace string // <console-ns>
	RuntimeNamespace string // namespaces.runtime

	// GatewayName is runtime.egressGateway.name (default adc-egress): the
	// Gateway every generated route attaches to, listener "http" (docs/06
	// §2.2).
	GatewayName string
	// BaseURL is runtime.egressGateway.baseUrl (default
	// http://<GatewayName>.<console-ns>.svc.cluster.local:8080): the origin
	// of every Runtime Agent's EgressPolicy destination (docs/06 §2.2, §4).
	BaseURL string
	// TokenHeader is runtime.egressGateway.tokenHeader (default
	// X-ADC-Gateway-Token): the gateway-token header (docs/06 §2.4).
	TokenHeader string

	// TokenStore is secrets.storeRef: the ESO store the gateway tokens are
	// read from (docs/06 §2.4 item 1).
	TokenStore kobj.StoreRef
	// TokenStoreInKubernetes is true when TokenStore is the chart's
	// Kubernetes-backed store: the ExternalSecrets then read the token value
	// Secret itself and no PushSecret is generated (G1 SP-15; as for
	// Credentials, docs/06 §3.1).
	TokenStoreInKubernetes bool
	// RemoteKeyPrefix is secrets.remoteKeyPrefix (e.g. "adc/"): tokens live
	// under <prefix>gateway-tokens/<a> (docs/06 §2.4 item 1).
	RemoteKeyPrefix string
}

// Helm defaults (docs/04 §9.1).
const (
	DefaultGatewayName = "adc-egress"
	DefaultTokenHeader = "X-ADC-Gateway-Token"
	// GatewayListener is the listener of the egress Gateway the generated
	// routes attach to (docs/06 §2.2).
	GatewayListener = "http"
)

// Generator generates the egress objects. Package kagent calls Connection
// from GenerateConnection and Worker from GenerateWorker.
type Generator struct {
	cfg   Config
	store credentials.CredentialStore
}

// New returns an egress generator; store writes the gateway tokens.
func New(cfg Config, store credentials.CredentialStore) *Generator {
	if cfg.GatewayName == "" {
		cfg.GatewayName = DefaultGatewayName
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = "http://" + cfg.GatewayName + "." + cfg.ConsoleNamespace + ".svc.cluster.local:8080"
	}
	if cfg.TokenHeader == "" {
		cfg.TokenHeader = DefaultTokenHeader
	}
	return &Generator{cfg: cfg, store: store}
}

// errNotImplemented marks the parts epic C14 has not built yet.
var errNotImplemented = errors.New("egress: not implemented")

// Worker returns, for every Runtime Agent of w with at least one Connection
// or GitRepository, its egress objects (part of
// runtime.RuntimeAdapter.GenerateWorker); nothing for the others.
func (g *Generator) Worker(ctx context.Context, w runtime.WorkerDesired) ([]core.Manifest, error) {
	return nil, errNotImplemented
}
