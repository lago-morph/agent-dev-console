// Package generator is the generator core (C6 in docs/04
// §3.6; epic C4): it turns the console objects of one git tree and the Helm
// configuration into the desired state of the runtime objects, which the
// RuntimeAdapter translates into kagent manifests, and generates the routing
// table ConfigMap of the Inbound Auth Proxy itself. It holds the console's own
// logic and is tested against fakes.RuntimeAdapter. It reads no cluster
// state.
package generator

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
	"github.com/lago-morph/agent-dev-console/pkg/endpoints"
	"github.com/lago-morph/agent-dev-console/pkg/inbound"
	"github.com/lago-morph/agent-dev-console/pkg/ingress"
	"github.com/lago-morph/agent-dev-console/pkg/prompt"
	"github.com/lago-morph/agent-dev-console/pkg/runtime"
	"github.com/lago-morph/agent-dev-console/pkg/secretstore"
)

// IdentitySubjectPrefix is the routing table's identity.subjectPrefix
// (docs/06 §6.5).
const IdentitySubjectPrefix = "endpoint:"

// Field error codes of the generator (docs/05 DM-INV-02, DM-INV-05; docs/04
// §4.3.3 RuntimeAgentNameCollision).
const (
	CodeRuntimeAgentNameCollision = "RuntimeAgentNameCollision"
	CodeRuntimeAgentNameInvalid   = "RuntimeAgentNameInvalid"
)

// Config is the Helm configuration the generator core uses (docs/04 §9.1).
type Config struct {
	ConsoleNamespace string // the console namespace (<console-ns>)
	RuntimeNamespace string // namespaces.runtime (<runtime-ns>)
	// EgressURL returns the agent-facing origin of Connection or
	// GitRepository c; the base URL of origin <o> is EgressURL(c)/<o>
	// (docs/06 §2.3). It comes from the Runtime Adapter's configuration
	// (kagent: egress.Config.ConnectionURL, the per-Connection Service of
	// the egress Gateway, owner decision A6).
	EgressURL func(c string) string
	// CloneRoot is gitRepositories.cloneRoot (docs/00 §20.9).
	CloneRoot string
	// Sides holds inbound.<side>.ingress and .dns per side.
	Sides map[endpoints.Side]SideConfig
	// InboundUpstream is the routing table's upstream: the agentgateway
	// inbound Gateway, http://<inbound.ingressGateway.name>.<console-ns>.svc.cluster.local:<listenerPort>.
	InboundUpstream string
}

// SideConfig is the Helm ingress and DNS configuration of one side.
type SideConfig struct {
	Ingress *runtime.IngressConfig // nil = no generated route
	DNS     *runtime.DNSConfig
}

// Backends are the backend points the generator core writes manifests
// through (docs/04 §4.4), wired in cmd/adc-console/compose.go. Runtime is
// the kagent Runtime Adapter (or a fake in tests).
type Backends struct {
	Runtime runtime.RuntimeAdapter
	// Secrets generates the External Secrets objects of every Credential
	// (pkg/secretstore/eso, or a fake in tests).
	Secrets secretstore.Generator
	// Ingress generates the side routes of every Endpoint
	// (pkg/ingress/gatewayapi, or a fake in tests).
	Ingress ingress.Generator
}

// Generator is the generator core. It is safe for concurrent use if its
// renderer, resolver and backends are.
type Generator struct {
	cfg      Config
	renderer prompt.PromptRenderer
	resolver endpoints.EndpointResolver
	adapter  runtime.RuntimeAdapter
	secrets  secretstore.Generator
	ingress  ingress.Generator
}

// New returns a generator core.
func New(cfg Config, renderer prompt.PromptRenderer, resolver endpoints.EndpointResolver, b Backends) *Generator {
	cfg.CloneRoot = strings.TrimRight(cfg.CloneRoot, "/")
	return &Generator{cfg: cfg, renderer: renderer, resolver: resolver, adapter: b.Runtime, secrets: b.Secrets, ingress: b.Ingress}
}

// Plan is the desired state of one tree in console terms.
type Plan struct {
	Tree *Tree
	// Workers holds every Worker, sorted by name (also those without Runtime
	// Agents).
	Workers []runtime.WorkerDesired
	// Connections holds the Connections and GitRepositories attached to at
	// least one Runtime Agent: Connections sorted by name, then
	// GitRepositories sorted by name (docs/06 §3.4).
	Connections []runtime.ConnectionDesired
	// Endpoints holds every Endpoint, sorted by name (disabled ones with no
	// Sides).
	Endpoints []runtime.EndpointDesired
	// Routes is the routing table with its hashes set (docs/06 §6.5).
	Routes inbound.RouteTable
}

// RuntimeAgent is one Runtime Agent of the tree.
type RuntimeAgent struct {
	Name, Worker, Model string
}

var dnsLabel = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)

// RuntimeAgents returns the Runtime Agents of the tree, sorted by Worker and
// then in modelRefs order: <worker>-<model> per Model of each Worker
// (FR-071). Errors (*errs.ValidationError): a reference to a missing Model;
// an id that is not a DNS label of at most maxLen characters
// (RuntimeAgentNameInvalid, DM-INV-02); two equal ids across the
// installation (RuntimeAgentNameCollision, DM-INV-05), e.g. Worker a-b +
// Model c and Worker a + Model b-c.
func RuntimeAgents(t *Tree, maxLen int) ([]RuntimeAgent, error) {
	r := &refResolver{t: t}
	var out []RuntimeAgent
	seen := map[string]RuntimeAgent{}
	for _, w := range t.Workers {
		for i, ref := range w.Spec.ModelRefs {
			path := fmt.Sprintf("Worker/%s.spec.modelRefs[%d]", w.Name, i)
			m, ok := r.name(core.KindModel, ref.ID, path)
			if !ok {
				continue
			}
			a := RuntimeAgent{Name: w.Name + "-" + m, Worker: w.Name, Model: m}
			if len(a.Name) > maxLen || !dnsLabel.MatchString(a.Name) {
				r.errs = append(r.errs, errs.FieldError{Path: path, Code: CodeRuntimeAgentNameInvalid,
					Message: fmt.Sprintf("Runtime Agent id %q is not a DNS label of at most %d characters", a.Name, maxLen)})
				continue
			}
			if prev, dup := seen[a.Name]; dup {
				r.errs = append(r.errs, errs.FieldError{Path: path, Code: CodeRuntimeAgentNameCollision,
					Message: fmt.Sprintf("Runtime Agent id %q of Worker %q and Model %q equals that of Worker %q and Model %q", a.Name, a.Worker, a.Model, prev.Worker, prev.Model)})
				continue
			}
			seen[a.Name] = a
			out = append(out, a)
		}
	}
	return out, r.err()
}

// Plan builds the desired state of a tree. Errors: *errs.ValidationError
// (unresolved references, Runtime Agent ids, prompt rendering).
func (g *Generator) Plan(ctx context.Context, t *Tree) (*Plan, error) {
	agents, err := RuntimeAgents(t, g.adapter.Capabilities().MaxRuntimeAgentName)
	if err != nil {
		return nil, err
	}
	agentsOf := map[string][]RuntimeAgent{}
	for _, a := range agents {
		agentsOf[a.Worker] = append(agentsOf[a.Worker], a)
	}
	r := &refResolver{t: t}
	p := &Plan{Tree: t}

	// Endpoints first: Workers need their type and sides.
	eps := map[string]runtime.EndpointDesired{}
	subscribers := map[string][]runtime.Subscriber{}
	for _, w := range t.Workers {
		for i, ref := range w.Spec.EndpointRefs {
			e, ok := r.name(core.KindEndpoint, ref.ID, fmt.Sprintf("Worker/%s.spec.endpointRefs[%d]", w.Name, i))
			if !ok {
				continue
			}
			for _, a := range agentsOf[w.Name] {
				subscribers[e] = append(subscribers[e], runtime.Subscriber{Worker: w.Name, RuntimeAgent: a.Name})
			}
		}
	}
	for _, e := range t.Endpoints {
		d := g.endpointDesired(r, e, subscribers[e.Name])
		eps[e.Name] = d
		p.Endpoints = append(p.Endpoints, d)
	}

	attached := map[core.ObjectRef][]string{} // Connection / GitRepository -> Runtime Agents
	for _, w := range t.Workers {
		d, err := g.workerDesired(ctx, r, w, agentsOf[w.Name], eps)
		if err != nil {
			return nil, err
		}
		p.Workers = append(p.Workers, d)
		crefs := connectionRefs(r, w)
		for _, a := range agentsOf[w.Name] {
			for _, c := range crefs {
				attached[c] = append(attached[c], a.Name)
			}
		}
	}
	for _, c := range t.Connections {
		if as := attached[core.ObjectRef{Kind: core.KindConnection, Name: c.Name}]; len(as) > 0 {
			p.Connections = append(p.Connections, runtime.ConnectionDesired{Connection: c, OriginCredentials: originCredentials(r, c), RuntimeAgents: sortedUnique(as)})
		}
	}
	for _, gr := range t.GitRepositories {
		if as := attached[core.ObjectRef{Kind: core.KindGitRepository, Name: gr.Name}]; len(as) > 0 {
			var cred *runtime.SecretKeyRef
			if a := gr.Spec.Auth; a != nil {
				cred = slot(r, a.CredentialRef, a.SecretRef, "GitRepository/"+gr.Name+".spec.auth")
			}
			p.Connections = append(p.Connections, runtime.ConnectionDesired{GitRepository: gr, Credential: cred, RuntimeAgents: sortedUnique(as)})
		}
	}
	if err := r.err(); err != nil {
		return nil, err
	}
	rt, err := g.routeTable(p.Endpoints, repoFilters(r, t))
	if err != nil {
		return nil, err
	}
	p.Routes = rt
	return p, nil
}

// originCredentials resolves the credential slot of every origin of a
// Connection that has one (spec.egress.origins[].credential, docs/00 §31,
// docs/06 §3.1), keyed by origin name. Origins without a credential are left
// out; nil when no origin has one.
func originCredentials(r *refResolver, c *v1alpha1.Connection) map[string]*runtime.SecretKeyRef {
	var out map[string]*runtime.SecretKeyRef
	for i, o := range c.Spec.Egress.Origins {
		b := o.Credential
		if b == nil {
			continue
		}
		s := slot(r, b.CredentialRef, b.SecretRef, fmt.Sprintf("Connection/%s.spec.egress.origins[%d].credential", c.Name, i))
		if s == nil {
			continue
		}
		if out == nil {
			out = map[string]*runtime.SecretKeyRef{}
		}
		out[o.Name] = s
	}
	return out
}

// repoFilters returns, per Worker name, the GitRepository filters of its
// webhook routes (bead adc-eye.1): for a Worker with at least one
// gitRepositoryRefs entry carrying filterTo, every resolvable GitRepository
// of the Worker in Worker order with its filterTo ("" = any path), URL and
// credential; Workers without filterTo are absent.
func repoFilters(r *refResolver, t *Tree) map[string][]inbound.RepoFilter {
	repos := map[string]*v1alpha1.GitRepository{}
	for _, gr := range t.GitRepositories {
		repos[gr.Name] = gr
	}
	out := map[string][]inbound.RepoFilter{}
	for _, w := range t.Workers {
		filtered := false
		for _, ref := range w.Spec.GitRepositoryRefs {
			filtered = filtered || ref.FilterTo != ""
		}
		if !filtered {
			continue
		}
		fs := []inbound.RepoFilter{}
		for _, ref := range w.Spec.GitRepositoryRefs {
			n, ok := t.NameOf(core.KindGitRepository, ref.ID)
			gr := repos[n]
			if !ok || gr == nil {
				continue // reported by connectionRefs
			}
			f := inbound.RepoFilter{GitRepository: gr.Name, URL: gr.Spec.URL, Path: ref.FilterTo}
			if a := gr.Spec.Auth; a != nil {
				if s := slot(r, a.CredentialRef, a.SecretRef, "GitRepository/"+gr.Name+".spec.auth"); s != nil {
					f.Auth = &inbound.RepoAuth{Credential: inbound.SecretKey{Secret: s.Name, Key: s.Key},
						Scheme: a.Scheme, Username: a.Username, HeaderName: a.HeaderName, Format: a.Format}
				}
			}
			fs = append(fs, f)
		}
		out[w.Name] = fs
	}
	return out
}

// connectionRefs returns the Connections, then the GitRepositories, of a
// Worker in Worker order (unresolved references are recorded in r).
func connectionRefs(r *refResolver, w *v1alpha1.Worker) []core.ObjectRef {
	var out []core.ObjectRef
	for i, ref := range w.Spec.ConnectionRefs {
		if n, ok := r.t.NameOf(core.KindConnection, ref.ID); ok {
			out = append(out, core.ObjectRef{Kind: core.KindConnection, Name: n})
		} else {
			r.name(core.KindConnection, ref.ID, fmt.Sprintf("Worker/%s.spec.connectionRefs[%d]", w.Name, i))
		}
	}
	for i, ref := range w.Spec.GitRepositoryRefs {
		if n, ok := r.t.NameOf(core.KindGitRepository, ref.ID); ok {
			out = append(out, core.ObjectRef{Kind: core.KindGitRepository, Name: n})
		} else {
			r.name(core.KindGitRepository, ref.ID, fmt.Sprintf("Worker/%s.spec.gitRepositoryRefs[%d]", w.Name, i))
		}
	}
	return out
}

// slot resolves a credential slot (docs/06 §3.1): credentialRef ->
// adc-cred-<cred> / value; secretRef -> as given; neither -> nil.
func slot(r *refResolver, cref *v1alpha1.LocalObjectRef, sref *v1alpha1.SecretKeyRef, path string) *runtime.SecretKeyRef {
	switch {
	case cref != nil:
		n, ok := r.name(core.KindCredential, cref.ID, path+".credentialRef")
		if !ok {
			return nil
		}
		return &runtime.SecretKeyRef{Name: CredentialSecretName(n), Key: CredentialSecretKey, FromCredential: n}
	case sref != nil:
		return &runtime.SecretKeyRef{Name: sref.Name, Key: sref.Key}
	}
	return nil
}

// CredentialSecretKey is the key of a materialised Credential Secret
// (docs/06 §3.1).
const CredentialSecretKey = "value"

// CredentialSecretName is the Secret (and ExternalSecret) a console
// Credential is materialised as in a consumer namespace (docs/06 §3.1).
func CredentialSecretName(credential string) string { return "adc-cred-" + credential }

func sortedUnique(in []string) []string {
	out := append([]string(nil), in...)
	sort.Strings(out)
	j := 0
	for i, s := range out {
		if i == 0 || s != out[j-1] {
			out[j] = s
			j++
		}
	}
	return out[:j]
}

// enabledSides returns the sides an Endpoint is enabled on that are also
// configured in Helm, in the order internal, external.
func (g *Generator) enabledSides(e *v1alpha1.Endpoint) []endpoints.Side {
	var out []endpoints.Side
	if e.Spec.Internal && g.resolver.SideConfigured(endpoints.SideInternal) {
		out = append(out, endpoints.SideInternal)
	}
	if e.Spec.External && g.resolver.SideConfigured(endpoints.SideExternal) {
		out = append(out, endpoints.SideExternal)
	}
	return out
}

// Modes returns the invocation modes an Endpoint type serves (FR-186; docs/06
// §3.7).
func Modes(endpointType v1alpha1.EndpointType) []string {
	if endpointType == v1alpha1.EndpointTypeWebhook {
		return []string{"async"}
	}
	return []string{"async", "sync", "sync-streaming"}
}

func (g *Generator) endpointDesired(r *refResolver, e *v1alpha1.Endpoint, subs []runtime.Subscriber) runtime.EndpointDesired {
	d := runtime.EndpointDesired{Endpoint: e.Name, Type: string(e.Spec.Type), Modes: Modes(e.Spec.Type)}
	for _, s := range g.enabledSides(e) {
		base, _ := g.resolver.EndpointBaseURL(s, "")
		sc := g.cfg.Sides[s]
		d.Sides = append(d.Sides, runtime.EndpointSide{
			Side: string(s), BaseURL: strings.TrimSuffix(base, "/"), BasePath: g.resolver.BasePath(s),
			Ingress: sc.Ingress, DNS: sc.DNS,
		})
	}
	if e.Spec.Type != v1alpha1.EndpointTypeOpen {
		d.Credential = slot(r, e.Spec.CredentialRef, e.Spec.SecretRef, "Endpoint/"+e.Name+".spec")
	}
	if e.Spec.Type == v1alpha1.EndpointTypeWebhook {
		d.Webhook = e.Spec.Webhook
	}
	d.Subscribers = append([]runtime.Subscriber(nil), subs...)
	sort.Slice(d.Subscribers, func(i, j int) bool {
		a, b := d.Subscribers[i], d.Subscribers[j]
		if a.Worker != b.Worker {
			return a.Worker < b.Worker
		}
		return a.RuntimeAgent < b.RuntimeAgent
	})
	return d
}

func (g *Generator) workerDesired(ctx context.Context, r *refResolver, w *v1alpha1.Worker, agents []RuntimeAgent, eps map[string]runtime.EndpointDesired) (runtime.WorkerDesired, error) {
	d := runtime.WorkerDesired{Worker: w.Name, Description: w.Spec.Description}
	for _, ref := range w.Spec.EndpointRefs {
		n, ok := r.t.NameOf(core.KindEndpoint, ref.ID)
		if !ok {
			continue // recorded while collecting subscribers
		}
		ed := eps[n]
		sub := runtime.EndpointSubscription{Endpoint: n, Type: ed.Type, Enabled: len(ed.Sides) > 0}
		for _, s := range ed.Sides {
			sub.Sides = append(sub.Sides, s.Side)
		}
		d.Subscriptions = append(d.Subscriptions, sub)
	}
	if len(agents) == 0 {
		return d, nil
	}
	in, conns := g.renderInput(r, w)
	for _, a := range agents {
		in.ModelName = a.Model
		rendered, err := g.renderer.Render(ctx, in)
		if err != nil {
			return d, prefixPaths(err, "Worker/"+w.Name+".spec.systemPrompt", "chain")
		}
		ra := runtime.RuntimeAgentDesired{Name: a.Name, Model: a.Model, Prompt: rendered, Connections: conns}
		for _, sub := range d.Subscriptions {
			if !sub.Enabled {
				continue
			}
			var sides []endpoints.Side
			for _, s := range sub.Sides {
				sides = append(sides, endpoints.Side(s))
			}
			ra.EndpointURLs = append(ra.EndpointURLs, g.resolver.URLs(sub.Endpoint, sub.Type, sides, w.Name, a.Model)...)
		}
		d.RuntimeAgents = append(d.RuntimeAgents, ra)
	}
	return d, nil
}

// prefixPaths rewrites the field paths of a *errs.ValidationError that start
// with old to start with prefix.
func prefixPaths(err error, prefix, old string) error {
	var ve *errs.ValidationError
	if !errors.As(err, &ve) {
		return err
	}
	out := &errs.ValidationError{Fields: make([]errs.FieldError, len(ve.Fields))}
	for i, f := range ve.Fields {
		f.Path = prefix + strings.TrimPrefix(f.Path, old)
		out.Fields[i] = f
	}
	return out
}

// renderInput builds the Prompt Renderer input of a Worker (identical for
// all its Runtime Agents but ModelName) and the names of its Connections and
// GitRepositories in Worker order.
func (g *Generator) renderInput(r *refResolver, w *v1alpha1.Worker) (prompt.RenderInput, []string) {
	in := prompt.RenderInput{WorkerName: w.Name, Prompts: map[string]string{}}
	for i, it := range w.Spec.SystemPrompt {
		var ci prompt.ChainItem
		if it.PromptRef != nil {
			n, ok := r.name(core.KindPrompt, it.PromptRef.ID, fmt.Sprintf("Worker/%s.spec.systemPrompt[%d].promptRef", w.Name, i))
			if !ok {
				continue
			}
			if p, ok := byName(r.t.Prompts, n); ok {
				in.Prompts[n] = p.Spec.Text
			}
			ci.PromptRef = n
		}
		if it.Text != nil {
			ci.Inline = *it.Text
		}
		in.Chain = append(in.Chain, ci)
	}
	var names []string
	for _, ref := range connectionRefs(&refResolver{t: r.t}, w) {
		names = append(names, ref.Name)
		switch ref.Kind {
		case core.KindConnection:
			c, _ := byName(r.t.Connections, ref.Name)
			ci := prompt.ConnectionInfo{Name: c.Name, Description: c.Spec.Description}
			for _, o := range c.Spec.Egress.Origins {
				oi := prompt.OriginInfo{BaseURL: g.egressBase(c.Name, o.Name), Origin: o.Origin}
				for _, ru := range o.Rules {
					ri := prompt.RuleInfo{Path: ru.Path}
					for _, m := range ru.Methods {
						ri.Methods = append(ri.Methods, string(m))
					}
					oi.Rules = append(oi.Rules, ri)
				}
				ci.Origins = append(ci.Origins, oi)
			}
			in.Connections = append(in.Connections, ci)
		case core.KindGitRepository:
			gr, _ := byName(r.t.GitRepositories, ref.Name)
			origin, path := splitURL(gr.Spec.URL)
			base := g.egressBase(gr.Name, GitOriginName)
			in.Connections = append(in.Connections, prompt.ConnectionInfo{Name: gr.Name, Description: gr.Spec.Description,
				Origins: []prompt.OriginInfo{{BaseURL: base, Origin: origin, Rules: []prompt.RuleInfo{{Methods: []string{"GET", "POST"}, Path: path}}}}})
			in.GitRepos = append(in.GitRepos, prompt.GitRepoInfo{Name: gr.Name, RemoteURL: gr.Spec.URL,
				GatewayURL: base + path, CloneDirectory: g.cfg.CloneRoot + "/" + gr.Name})
		}
	}
	return in, names
}

// GitOriginName is the fixed origin name of a GitRepository's derived egress
// (docs/06 §3.5).
const GitOriginName = "git"

func (g *Generator) egressBase(c, o string) string {
	return strings.TrimRight(g.cfg.EgressURL(c), "/") + "/" + o
}

// splitURL splits an https URL into its origin (scheme://host[:port]) and its
// path without trailing "/".
func splitURL(raw string) (origin, path string) {
	u, err := url.Parse(raw)
	if err != nil {
		return raw, ""
	}
	return u.Scheme + "://" + u.Host, strings.TrimRight(u.EscapedPath(), "/")
}
