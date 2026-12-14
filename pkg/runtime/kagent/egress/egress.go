package egress

import (
	"context"
	"errors"

	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/credentials"
	"github.com/lago-morph/agent-dev-console/pkg/runtime"
)

// Config is the Helm configuration the egress generator uses. Epic C14 adds
// the fields it needs (e.g. runtime.egressGateway.*).
type Config struct {
	ConsoleNamespace string // <console-ns>
	RuntimeNamespace string // namespaces.runtime
}

// Generator generates the egress objects. Package kagent calls Connection
// from GenerateConnection and Worker from GenerateWorker.
type Generator struct {
	cfg   Config
	store credentials.CredentialStore
}

// New returns an egress generator; store writes the gateway tokens.
func New(cfg Config, store credentials.CredentialStore) *Generator {
	return &Generator{cfg: cfg, store: store}
}

// errNotImplemented marks the skeleton (bead adc-w4m); epic C14 replaces it.
var errNotImplemented = errors.New("egress: not implemented")

// Connection returns the egress objects of one Connection or GitRepository
// (runtime.RuntimeAdapter.GenerateConnection).
func (g *Generator) Connection(c runtime.ConnectionDesired) ([]core.Manifest, error) {
	return nil, errNotImplemented
}

// Worker returns, for every Runtime Agent of w with at least one Connection
// or GitRepository, its egress objects (part of
// runtime.RuntimeAdapter.GenerateWorker); nothing for the others.
func (g *Generator) Worker(ctx context.Context, w runtime.WorkerDesired) ([]core.Manifest, error) {
	return nil, errNotImplemented
}
