package api

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
	"github.com/lago-morph/agent-dev-console/pkg/endpoints"
	"github.com/lago-morph/agent-dev-console/pkg/runtime/generator"
)

// Settings are the Helm values the API reports in E2 (GET /config) that no
// other dependency holds (docs/04 §9.1).
type Settings struct {
	// ConsoleURL is endpoints.external.url, the console's external URL
	// (FR-141).
	ConsoleURL string
	// GitCloneRoot is gitRepositories.cloneRoot (docs/00 §20.9).
	GitCloneRoot string
	// Inbound holds, per configured side, whether the installation manages
	// its ingress (inbound.<side>.ingress set) and DNS (inbound.<side>.dns
	// set). The base URLs come from the EndpointResolver.
	Inbound map[endpoints.Side]SideSettings
}

// SideSettings is what E2 reports about one side besides its base URL.
type SideSettings struct {
	Ingress, DNS bool
}

// promptBytes is the Prompt text limit (DM-INV-20, docs/00 §18.8).
const promptBytes = 64 << 10

// Hints of E37 (docs/04 §4.3.5).
const (
	hintNoModels          = "NoModels"
	hintNoEnabledEndpoint = "NoEnabledEndpoint"
	hintWebhookInputOnly  = "WebhookInputOnly"
)

// modelNote is the general note of E37 that the APIs of the Worker's Models
// are permitted for its agents (docs/00 §19.3 A-30, FR-058).
const modelNote = "The API endpoint of each Model (URL and path) is permitted for this Worker's agents."

// GetConfig implements E2: the installation configuration from the Helm
// values (docs/04 §4.3.4).
func (s *Server) GetConfig(w http.ResponseWriter, _ *http.Request) {
	caps := s.d.Runtime.Capabilities()
	var c Config
	c.Limits.PromptBytes = promptBytes
	c.ConsoleUrl = s.d.Settings.ConsoleURL
	c.GitCloneRoot = s.d.Settings.GitCloneRoot
	c.Harness = s.d.Runtime.PlatformTemplate().Harness
	c.Capabilities.Providers = []ProviderName{}
	for _, p := range caps.Providers {
		c.Capabilities.Providers = append(c.Capabilities.Providers, ProviderName(p))
	}
	c.Capabilities.RequestForms = requestForms(caps.RequestForms)
	c.Inbound.Internal = s.inboundSide(endpoints.SideInternal)
	c.Inbound.External = s.inboundSide(endpoints.SideExternal)
	c.ReservedEndpointNames = slices.Clone(reservedNames[core.KindEndpoint])
	c.KindDefaults = KindDefaults{
		Worker:        s.kindDefault(core.KindWorker),
		Model:         s.kindDefault(core.KindModel),
		Connection:    s.kindDefault(core.KindConnection),
		Gitrepository: s.kindDefault(core.KindGitRepository),
		Prompt:        s.kindDefault(core.KindPrompt),
		Credential:    s.kindDefault(core.KindCredential),
		Endpoint:      s.endpointKindDefault(),
	}
	writeJSON(w, http.StatusOK, c)
}

// inboundSide is E2's view of a side; nil when no base URL is configured.
func (s *Server) inboundSide(side endpoints.Side) *InboundSide {
	base, ok := s.sideBaseURL(side)
	if !ok {
		return nil
	}
	ss := s.d.Settings.Inbound[side]
	return &InboundSide{BaseUrl: base, Ingress: ss.Ingress, Dns: ss.DNS}
}

// sideBaseURL is inbound.<side>.baseUrl as the resolver normalised it.
func (s *Server) sideBaseURL(side endpoints.Side) (string, bool) {
	base, ok := s.d.Endpoints.EndpointBaseURL(side, "")
	return strings.TrimSuffix(base, "/"), ok
}

// kindDefault is the configured default of one kind (docs/05 §2.2.1). A
// kind missing from KindDefaults is admin-only (authz.KindDefaults).
func (s *Server) kindDefault(k core.Kind) KindDefault {
	kd := s.d.KindDefaults[k]
	return KindDefault{
		Permissions:     Flags{AdminEdit: kd.Permissions.AdminEdit, AdminConnect: kd.Permissions.AdminConnect},
		AdminOnlyCreate: s.d.KindDefaults.AdminOnlyCreate(k),
	}
}

// endpointKindDefault is kindDefault for Endpoints, with the side flags
// preselected on create (Helm defaults.endpoint.internal / .external).
func (s *Server) endpointKindDefault() EndpointKindDefault {
	kd := s.kindDefault(core.KindEndpoint)
	out := EndpointKindDefault{Permissions: kd.Permissions, AdminOnlyCreate: kd.AdminOnlyCreate}
	var other struct {
		Internal *bool `json:"internal"`
		External *bool `json:"external"`
	}
	if raw := s.d.KindDefaults[core.KindEndpoint].Other; len(raw) > 0 && json.Unmarshal(raw, &other) == nil &&
		(other.Internal != nil || other.External != nil) {
		out.Other = &struct {
			External *bool `json:"external,omitempty"`
			Internal *bool `json:"internal,omitempty"`
		}{External: other.External, Internal: other.Internal}
	}
	return out
}

func requestForms(m map[string]string) RequestForms {
	return RequestForms{Async: m["async"], Sync: m["sync"], SyncStreaming: m["sync-streaming"]}
}

// GetPlatform implements E38: the platform harness, read-only (FR-077).
func (s *Server) GetPlatform(w http.ResponseWriter, _ *http.Request) {
	t := s.d.Runtime.PlatformTemplate()
	writeJSON(w, http.StatusOK, Platform{Harness: t.Harness, HarnessImage: t.HarnessImage, Template: t.Template})
}

// ListModelProviders implements E45: the configured providers, model ids
// and fields for the Model form (docs/04 §4.2.17; FR-056).
func (s *Server) ListModelProviders(w http.ResponseWriter, _ *http.Request) {
	out := []Provider{}
	for _, p := range s.d.Models.Providers() {
		dto := Provider{Name: ProviderName(p.Name), Models: append([]string{}, p.Models...), Fields: []ModelFieldDef{}}
		for _, f := range p.Fields {
			fd := ModelFieldDef{Name: f.Name, Type: ModelFieldDefType(f.Type), Default: f.Default}
			if len(f.Values) > 0 {
				fd.Values = ptr(slices.Clone(f.Values))
			}
			if f.Required {
				fd.Required = ptr(true)
			}
			dto.Fields = append(dto.Fields, fd)
		}
		out = append(out, dto)
	}
	writeJSON(w, http.StatusOK, out)
}

// endpointInfo is what the URL reads need of one Endpoint.
type endpointInfo struct {
	name    string
	typ     v1alpha1.EndpointType
	enabled bool             // internal || external (resource.enabled)
	sides   []endpoints.Side // enabled sides, internal first
}

func newEndpointInfo(e *v1alpha1.Endpoint) endpointInfo {
	i := endpointInfo{name: e.Name, typ: e.Spec.Type, enabled: e.Spec.Internal || e.Spec.External}
	if e.Spec.Internal {
		i.sides = append(i.sides, endpoints.SideInternal)
	}
	if e.Spec.External {
		i.sides = append(i.sides, endpoints.SideExternal)
	}
	return i
}

func modes(t v1alpha1.EndpointType) []Mode {
	out := []Mode{}
	for _, m := range generator.Modes(t) {
		out = append(out, Mode(m))
	}
	return out
}

// urls returns the URLs of Runtime Agent <worker>-<model> through the
// Endpoint, per side, from the EndpointResolver (docs/04 §3.18; the same
// library the generator uses, IT-EP-08).
func (s *Server) urls(e endpointInfo, worker, model string) (internal, external *string) {
	for _, u := range s.d.Endpoints.URLs(e.name, string(e.typ), e.sides, worker, model) {
		switch u.Side {
		case endpoints.SideInternal:
			internal = ptr(u.URL)
		case endpoints.SideExternal:
			external = ptr(u.URL)
		}
	}
	return internal, external
}

// urlTree loads the decoded objects of the head tree for the URL reads.
func (s *Server) urlTree(r *http.Request) (*tree, *generator.Tree, error) {
	t, err := s.head(r)
	if err != nil {
		return nil, nil, err
	}
	gt, err := generator.Load(t)
	if err != nil {
		return nil, nil, err
	}
	return t, gt, nil
}

func find[T interface{ GetName() string }](list []T, name string) (T, bool) {
	for _, o := range list {
		if o.GetName() == name {
			return o, true
		}
	}
	var zero T
	return zero, false
}

// GetWorkerEndpoints implements E37: the Endpoint URLs of a Worker per
// Runtime Agent and subscribed Endpoint, and per Model its baseUrl with the
// general permission note (docs/04 §4.3.5; UC-18, FR-058, FR-175, A-30).
func (s *Server) GetWorkerEndpoints(w http.ResponseWriter, r *http.Request, name ObjectName) {
	t, gt, err := s.urlTree(r)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	wk, ok := find(gt.Workers, name)
	if !ok {
		s.writeError(w, r, &errs.NotFoundError{Ref: core.ObjectRef{Kind: core.KindWorker, Name: name}})
		return
	}
	caps := s.d.Runtime.Capabilities()
	out := WorkerEndpoints{
		Worker: wk.Name, Protocol: A2a, RequestForms: requestForms(caps.RequestForms),
		RuntimeAgents: []RuntimeAgentEndpoints{}, ModelNote: modelNote, Hints: []string{},
	}
	var subs []endpointInfo
	anyEnabled, anyWebhook := false, false
	for _, ref := range wk.Spec.EndpointRefs {
		n, ok := gt.NameOf(core.KindEndpoint, ref.ID)
		if !ok {
			continue
		}
		e, ok := find(gt.Endpoints, n)
		if !ok {
			continue
		}
		i := newEndpointInfo(e)
		subs = append(subs, i)
		anyEnabled = anyEnabled || i.enabled
		anyWebhook = anyWebhook || i.typ == v1alpha1.EndpointTypeWebhook
	}
	for _, ref := range wk.Spec.ModelRefs {
		n, ok := gt.NameOf(core.KindModel, ref.ID)
		if !ok {
			continue
		}
		ra := RuntimeAgentEndpoints{Name: wk.Name + "-" + n, Model: n, EndpointUrls: []EndpointUrl{}}
		if m, ok := find(gt.Models, n); ok {
			ra.ModelBaseUrl = m.Spec.BaseURL
		}
		for _, e := range subs {
			u := EndpointUrl{Endpoint: e.name, Type: EndpointType(e.typ), Modes: modes(e.typ)}
			if e.enabled {
				u.Internal, u.External = s.urls(e, wk.Name, n)
			} else {
				u.Disabled = ptr(true)
			}
			ra.EndpointUrls = append(ra.EndpointUrls, u)
		}
		out.RuntimeAgents = append(out.RuntimeAgents, ra)
	}
	if len(out.RuntimeAgents) == 0 {
		out.Hints = append(out.Hints, hintNoModels)
	}
	if !anyEnabled {
		out.Hints = append(out.Hints, hintNoEnabledEndpoint)
	}
	if anyWebhook {
		out.Hints = append(out.Hints, hintWebhookInputOnly)
	}
	w.Header().Set("X-ADC-Commit", string(t.commit))
	writeJSON(w, http.StatusOK, out)
}

// GetEndpointUrls implements E44: the Endpoint URLs of an Endpoint per
// subscribed Runtime Agent and enabled side (docs/04 §4.3.5; UI-22, FR-175).
func (s *Server) GetEndpointUrls(w http.ResponseWriter, r *http.Request, name ObjectName) {
	t, gt, err := s.urlTree(r)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	ep, ok := find(gt.Endpoints, name)
	if !ok {
		s.writeError(w, r, &errs.NotFoundError{Ref: core.ObjectRef{Kind: core.KindEndpoint, Name: name}})
		return
	}
	e := newEndpointInfo(ep)
	out := EndpointUrls{
		Endpoint: e.name, Type: EndpointType(e.typ), Modes: modes(e.typ), Enabled: e.enabled,
		Sides: []EndpointSideUrl{}, Subscribers: []EndpointSubscriber{},
	}
	for _, side := range e.sides {
		if base, ok := s.d.Endpoints.EndpointBaseURL(side, e.name); ok {
			out.Sides = append(out.Sides, EndpointSideUrl{Side: Side(side), BaseUrl: base})
		}
	}
	for _, wk := range gt.Workers { // sorted by name
		subscribed := false
		for _, ref := range wk.Spec.EndpointRefs {
			if ref.ID == ep.Labels[v1alpha1.LabelID] {
				subscribed = true
				break
			}
		}
		if !subscribed {
			continue
		}
		for _, ref := range wk.Spec.ModelRefs {
			n, ok := gt.NameOf(core.KindModel, ref.ID)
			if !ok {
				continue
			}
			sub := EndpointSubscriber{Worker: wk.Name, RuntimeAgent: wk.Name + "-" + n}
			if e.enabled {
				sub.Internal, sub.External = s.urls(e, wk.Name, n)
			}
			out.Subscribers = append(out.Subscribers, sub)
		}
	}
	w.Header().Set("X-ADC-Commit", string(t.commit))
	writeJSON(w, http.StatusOK, out)
}
