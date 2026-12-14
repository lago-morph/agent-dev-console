package kagent

import (
	"context"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/credentials"
	"github.com/lago-morph/agent-dev-console/pkg/inbound"
	"github.com/lago-morph/agent-dev-console/pkg/runtime"
	"github.com/lago-morph/agent-dev-console/pkg/runtime/kagent/agent"
	"github.com/lago-morph/agent-dev-console/pkg/runtime/kagent/egress"
	"github.com/lago-morph/agent-dev-console/pkg/runtime/kagent/ingress"
)

// Config is the Helm configuration of the kagent Runtime Adapter (docs/04
// §9.1). New copies the two namespaces into the sub-package configurations,
// so they are set here only.
type Config struct {
	ConsoleNamespace string // <console-ns>
	RuntimeNamespace string // namespaces.runtime
	// HarnessImage is Helm runtime.kagent.harness.image (read-only summary,
	// FR-077); the harness name is Agent.HarnessName.
	HarnessImage string
	// DefaultTemplateName is Helm runtime.kagent.defaultTemplate.name
	// (summary only; its spec is Agent.DefaultTemplateSpec).
	DefaultTemplateName string

	Agent   agent.Config
	Egress  egress.Config
	Ingress ingress.Config
}

// The adapter's constants (docs/04 §4.2.8; docs/06 §1.2, §6.3, §7).
const (
	// Name is Capabilities.Name.
	Name = "kagent"
	// MaxRuntimeAgentName: a Runtime Agent id is a DNS label (docs/05
	// DM-INV-02).
	MaxRuntimeAgentName = 63
)

// supportedInjection are the credential injection methods of egress
// (docs/06 §3.4, §3.5): Connection binding in: header (any format, which
// covers bearer) and in: query, GitRepository schemes bearer, basic,
// header. "query" stays while docs/09 A-56 is open (proposal D-3 of
// docs/owner-review/2026-12-14-orch/adc-w0t.md would drop it).
var supportedInjection = []string{"bearer", "header", "basic", "query"}

// egressGenerator and ingressGenerator are the parts of package egress and
// package ingress the adapter composes (layout: docs/owner-review/
// 2026-12-14-orch/adc-6yi.md item 1).
type egressGenerator interface {
	Connection(c runtime.ConnectionDesired) ([]core.Manifest, error)
	Worker(ctx context.Context, w runtime.WorkerDesired) ([]core.Manifest, error)
}

type ingressGenerator interface {
	Endpoint(e runtime.EndpointDesired) ([]core.Manifest, error)
	Inbound(t inbound.RouteTable) ([]core.Manifest, error)
	Worker(w runtime.WorkerDesired) ([]core.Manifest, error)
}

// Adapter is the kagent implementation of runtime.RuntimeAdapter. It is safe
// for concurrent use if the CredentialStore is.
type Adapter struct {
	cfg     Config
	caps    runtime.Capabilities
	agent   *agent.Generator
	egress  egressGenerator
	ingress ingressGenerator
}

var _ runtime.RuntimeAdapter = (*Adapter)(nil)

// New returns the kagent Runtime Adapter; store writes the gateway tokens.
func New(cfg Config, store credentials.CredentialStore) *Adapter {
	cfg.Agent.ConsoleNamespace, cfg.Agent.RuntimeNamespace = cfg.ConsoleNamespace, cfg.RuntimeNamespace
	cfg.Egress.ConsoleNamespace, cfg.Egress.RuntimeNamespace = cfg.ConsoleNamespace, cfg.RuntimeNamespace
	cfg.Ingress.ConsoleNamespace, cfg.Ingress.RuntimeNamespace = cfg.ConsoleNamespace, cfg.RuntimeNamespace
	return &Adapter{
		cfg:     cfg,
		caps:    capabilities(cfg),
		agent:   agent.New(cfg.Agent),
		egress:  egress.New(cfg.Egress, store),
		ingress: ingress.New(cfg.Ingress),
	}
}

func capabilities(cfg Config) runtime.Capabilities {
	return runtime.Capabilities{
		Name:                Name,
		MaxRuntimeAgentName: MaxRuntimeAgentName,
		Providers:           []string{string(v1alpha1.ModelProviderAnthropic)}, // MVP (docs/00 §21.7, §21.8)
		SupportedInjection:  append([]string(nil), supportedInjection...),
		CallerProtocol:      "a2a",
		RequestForms: map[string]string{
			"async":          "SendMessage with params.configuration.returnImmediately: true",
			"sync":           "SendMessage",
			"sync-streaming": "SendStreamingMessage",
		},
		InboundRewritePath: "/agents/" + cfg.RuntimeNamespace + "/<runtime-agent>",
	}
}

// Capabilities is constant per process. Callers must not modify the slices
// and map of the result.
func (a *Adapter) Capabilities() runtime.Capabilities { return a.caps }

// PlatformTemplate returns the summary of the platform harness (FR-077).
func (a *Adapter) PlatformTemplate() runtime.TemplateSummary {
	return runtime.TemplateSummary{
		Harness:      a.cfg.Agent.HarnessName,
		HarnessImage: a.cfg.HarnessImage,
		Template:     a.cfg.DefaultTemplateName,
	}
}

// GenerateCredential: package agent (docs/06 §3.1, §3.1.1).
func (a *Adapter) GenerateCredential(c *v1alpha1.Credential, consumerNamespaces []string) ([]runtime.Manifest, error) {
	return a.agent.Credential(c, consumerNamespaces)
}

// GenerateModel: package agent (docs/06 §3.2).
func (a *Adapter) GenerateModel(m *v1alpha1.Model, cred runtime.SecretKeyRef) ([]runtime.Manifest, error) {
	return a.agent.Model(m, cred)
}

// GeneratePrompt: package agent (docs/06 §3.3).
func (a *Adapter) GeneratePrompt(p *v1alpha1.Prompt) ([]runtime.Manifest, error) {
	return a.agent.Prompt(p)
}

// GenerateConnection: package egress (docs/06 §3.4, §3.5).
func (a *Adapter) GenerateConnection(c runtime.ConnectionDesired) ([]runtime.Manifest, error) {
	return a.egress.Connection(c)
}

// GenerateWorker returns the objects of package agent, then package egress,
// then package ingress for the same Worker (docs/04 §3.7 WorkerSync,
// GatewayToken, InboundSync).
func (a *Adapter) GenerateWorker(ctx context.Context, w runtime.WorkerDesired) ([]runtime.Manifest, error) {
	out, err := a.agent.Worker(w)
	if err != nil {
		return nil, err
	}
	eg, err := a.egress.Worker(ctx, w)
	if err != nil {
		return nil, err
	}
	in, err := a.ingress.Worker(w)
	if err != nil {
		return nil, err
	}
	return append(append(out, eg...), in...), nil
}

// GenerateEndpoint: package ingress (docs/06 §6.2).
func (a *Adapter) GenerateEndpoint(e runtime.EndpointDesired) ([]runtime.Manifest, error) {
	return a.ingress.Endpoint(e)
}

// GenerateInbound: package ingress (docs/06 §6.5).
func (a *Adapter) GenerateInbound(t inbound.RouteTable) ([]runtime.Manifest, error) {
	return a.ingress.Inbound(t)
}
