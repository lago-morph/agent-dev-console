package runtime

import (
	"context"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/endpoints"
	"github.com/lago-morph/agent-dev-console/pkg/inbound"
	"github.com/lago-morph/agent-dev-console/pkg/prompt"
)

// Manifest is one generated object, serialised for the GitOps repo (docs/04
// §4.2.8). It is an alias of core.Manifest, so that package objectstore does
// not import this package and the generator core (package runtime/generator)
// can use objectstore.Snapshot.
type Manifest = core.Manifest

// Capabilities describes a Runtime Adapter. It is constant per process.
type Capabilities struct {
	Name                string   // "kagent"
	MaxRuntimeAgentName int      // 63
	Providers           []string // anthropic in the MVP (docs/00 §21.7, §21.8); bedrock, openai post-MVP
	// SupportedInjection lists the credential injection methods: "bearer",
	// "header", "basic". Whether "query" is offered is an open owner question
	// (docs/09 A-56).
	SupportedInjection []string
	CallerProtocol     string // "a2a" — documented next to Endpoint URLs (docs/06 §7)
	// RequestForms maps each invocation mode to the A2A 1.0 request form
	// callers use (docs/06 §7): async → SendMessage +
	// configuration.returnImmediately: true; sync → SendMessage;
	// sync-streaming → SendStreamingMessage (header A2A-Version: 1.0).
	RequestForms map[string]string
	// InboundRewritePath is "/agents/<runtime-ns>/<runtime-agent>" (docs/06
	// §6.3).
	InboundRewritePath string
}

// WorkerDesired is the fully-resolved, runtime-neutral desired state of one
// Worker, built by the generator core (docs/04 §3.6).
type WorkerDesired struct {
	Worker string
	// Description is the Worker's description (docs/06 §3.6: written to
	// AgentTemplate.spec.description; empty keeps the default template's,
	// §3.6.1).
	Description   string
	RuntimeAgents []RuntimeAgentDesired // one per Model (FR-071)
	// Subscriptions are the Worker's endpointRefs resolved against the tree
	// (AS-11); disabled Endpoints are included with Enabled=false (no route,
	// URLs "disabled").
	Subscriptions []EndpointSubscription
}

// EndpointSubscription is one Endpoint a Worker subscribes to.
type EndpointSubscription struct {
	Endpoint string
	Type     string   // open | webhook | bearer-token
	Enabled  bool     // internal || external
	Sides    []string // enabled sides
}

// RuntimeAgentDesired is the desired state of one Runtime Agent of a Worker.
type RuntimeAgentDesired struct {
	Name         string // <worker>-<model>
	Model        string
	Prompt       prompt.Rendered
	Connections  []string                // Connections + GitRepositories (egress)
	EndpointURLs []endpoints.EndpointURL // from the EndpointResolver
}

// SecretKeyRef is a credential slot resolved for a consumer (docs/00 §19.2):
// either the materialised Credential (Secret adc-cred-<cred>, key per type)
// or the Secret named by a secretRef.
type SecretKeyRef struct {
	Name, Key      string
	FromCredential string // console Credential name; "" for a secretRef
}

// ConnectionDesired is the fully-resolved desired state of one Connection or
// GitRepository (egress only), built by the generator core (docs/04 §3.6) and
// translated by GenerateConnection into docs/04 §3.7 ConnectionSync / docs/06
// §3.4–§3.5. The generator core builds it only for a Connection or
// GitRepository attached to at least one Worker with Runtime Agents (docs/06
// §3.4: "generated only when >= 1 Runtime Agent uses <c>").
//
// The docs name this type without fields; the fields below are what docs/06
// §3.4, §3.5 and §2.4 item 3 read (provisional R0 decision, bead adc-mee,
// docs/owner-review/2026-12-14-orch/adc-mee.md).
type ConnectionDesired struct {
	// Exactly one of Connection / GitRepository is set. The object carries
	// its console name in metadata.name.
	Connection    *v1alpha1.Connection
	GitRepository *v1alpha1.GitRepository
	// Credential is the resolved credential slot of a GitRepository
	// (spec.auth) — and of the legacy Connection spec.credential until the
	// cleanup bead (adc-2l2.10) — as a Secret in the console namespace:
	// adc-cred-<cred> / value for a credentialRef, the named Secret / key for
	// a secretRef (docs/06 §3.1). nil when the object has no credential. How
	// it is sent (in / name / format, scheme / username / headerName) stays
	// in the object.
	Credential *SecretKeyRef
	// OriginCredentials are the resolved credential slots of a Connection's
	// origins (spec.egress.origins[].credential, docs/00 §31), keyed by
	// origin name, resolved as Credential is. An origin missing from the map
	// has no credential; nil for a GitRepository. How each is sent stays in
	// the origin's binding (decision log adc-2l2.1 item 8).
	OriginCredentials map[string]*SecretKeyRef
	// RuntimeAgents are the Runtime Agents (<worker>-<model>) of every Worker
	// attached to the object, sorted (the objects are generated only when
	// there is at least one, docs/06 §3.4).
	RuntimeAgents []string
}

// EndpointDesired is the fully-resolved desired state of one Endpoint
// (docs/05 §3.8), built by the generator core (docs/04 §3.6).
type EndpointDesired struct {
	Endpoint    string
	Type        string                        // open | webhook | bearer-token
	Modes       []string                      // derived (FR-186), UI only
	Sides       []EndpointSide                // enabled sides only; empty = disabled
	Credential  *SecretKeyRef                 // nil for open; Secret in the console namespace
	Webhook     *v1alpha1.WebhookEndpointSpec // webhook only (payload)
	Subscribers []Subscriber                  // (Worker, Runtime Agent) pairs from the tree
}

// EndpointSide is one enabled side of an Endpoint with the Helm configuration
// of that side.
type EndpointSide struct {
	Side     string         // internal | external
	BaseURL  string         // inbound.<side>.baseUrl
	BasePath string         // path component of BaseURL
	Ingress  *IngressConfig // inbound.<side>.ingress; nil = no generated route
	DNS      *DNSConfig     // inbound.<side>.dns
}

// IngressConfig is the Helm side ingress the generated route
// adc-ep-<e>-<side> attaches to. The docs name this type (docs/04 §4.2.8)
// without fields; the fields are the Helm keys of inbound.<side>.ingress that
// the generated route uses (docs/04 §3.7 EndpointSync, §9.1).
type IngressConfig struct {
	Gateway  GatewayRef // inbound.<side>.ingress.gateway: the route's parentRef
	Hostname string     // inbound.<side>.ingress.hostname: the route's hostname
}

// GatewayRef names a listener of a Gateway API Gateway
// (inbound.<side>.ingress.gateway {name, namespace, sectionName}).
type GatewayRef struct {
	Name, Namespace, SectionName string
}

// DNSConfig is the Helm DNS setting of a side (inbound.<side>.dns {provider,
// zone}, docs/04 §9.1). The docs name this type without fields; the fields
// are those Helm keys.
type DNSConfig struct {
	Provider string // e.g. external-dns
	Zone     string
}

// Subscriber is one Runtime Agent of a Worker that subscribes to an Endpoint.
type Subscriber struct{ Worker, RuntimeAgent string }

// TemplateSummary is the read-only view of the platform harness (FR-077),
// from the Helm values.
type TemplateSummary struct {
	Harness, HarnessImage, Template string
}

// RuntimeAdapter translates console objects into the manifests of the runtime
// objects (docs/04 §3.7, §4.2.8; field-level output: docs/06). It generates
// manifests for the GitOps commit; it applies nothing to the cluster, reads
// no cluster state and reports no status (A-28). Removal of a runtime object
// = its manifest is no longer generated. Generation is deterministic: the
// same tree and Helm values produce byte-identical manifests.
//
// The kagent implementation is package runtime/kagent; nothing outside it
// (and cmd/**) uses runtime types.
type RuntimeAdapter interface {
	// Capabilities is constant per process.
	Capabilities() Capabilities
	// GenerateCredential is called for every Credential of the tree. It
	// returns one ExternalSecret adc-cred-<name> per consuming namespace
	// (consumerNamespaces: the namespaces of the consumers that reference the
	// Credential through credentialRef; may be empty; secretRef slots
	// generate nothing) and, when the configured store is outside Kubernetes,
	// the PushSecret adc-push-<id> in the console namespace (docs/04 §3.5,
	// D-Q-48; docs/06 §3.1.1), whether or not the Credential has consumers.
	// The stable id is c.Labels[v1alpha1.LabelID] (docs/05 §2.0). Provisional
	// R0 decision (bead adc-mee): docs/04 §4.2.8 lists only the
	// ExternalSecrets, but no other method can return the PushSecret.
	GenerateCredential(c *v1alpha1.Credential, consumerNamespaces []string) ([]Manifest, error)
	// GenerateModel returns the runtime's model object for a valid Model
	// (DM-INV-41), with cred as its inference credential. Errors:
	// *errs.UnsupportedError.
	GenerateModel(m *v1alpha1.Model, cred SecretKeyRef) ([]Manifest, error)
	// GeneratePrompt returns the runtime's object for a Prompt contained by
	// at least one Worker with Runtime Agents.
	GeneratePrompt(p *v1alpha1.Prompt) ([]Manifest, error)
	// GenerateConnection returns the egress objects of a Connection or
	// GitRepository. Errors: *errs.UnsupportedError (e.g. injection method).
	GenerateConnection(c ConnectionDesired) ([]Manifest, error)
	// GenerateWorker returns the objects of every Runtime Agent of a Worker,
	// including its inbound route with one rule per subscribed enabled
	// Endpoint. It may write gateway tokens through the CredentialStore.
	// Errors: *errs.UnsupportedError, *errs.UnavailableError{secretStore}.
	GenerateWorker(ctx context.Context, w WorkerDesired) ([]Manifest, error)
	// GenerateEndpoint returns, for a valid Endpoint (DM-INV-33…39), one
	// ingress route per enabled side that has an Ingress.
	GenerateEndpoint(e EndpointDesired) ([]Manifest, error)
	// GenerateInbound returns the ConfigMap adc-inbound-routes (key
	// routes.yaml, docs/06 §6.5) for the table the generator core built from
	// the tree: nothing but the subscription pairs (DM-INV-38).
	GenerateInbound(table inbound.RouteTable) ([]Manifest, error)
	// PlatformTemplate returns the summary of the platform harness from the
	// Helm values.
	PlatformTemplate() TemplateSummary
}
