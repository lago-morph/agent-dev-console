package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/legacy"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/authz"
	"github.com/lago-morph/agent-dev-console/pkg/contracttest/fakes"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
	"github.com/lago-morph/agent-dev-console/pkg/endpoints"
	"github.com/lago-morph/agent-dev-console/pkg/models"
	"github.com/lago-morph/agent-dev-console/pkg/prompt"
	"github.com/lago-morph/agent-dev-console/pkg/runtime"
	"github.com/lago-morph/agent-dev-console/pkg/runtime/generator"
)

// The API test harness (docs/10 §2 "API" tier): the Server over the F0
// fakes, and every response validated against api/openapi.yaml (docs/07
// IT-API-08).

var (
	specOnce   sync.Once
	specRouter routers.Router
	specErr    error
)

func openAPIRouter(t *testing.T) routers.Router {
	t.Helper()
	specOnce.Do(func() {
		loader := openapi3.NewLoader()
		doc, err := loader.LoadFromFile("../../api/openapi.yaml")
		if err != nil {
			specErr = err
			return
		}
		doc.Servers = nil // match paths without a host
		specRouter, specErr = legacy.NewRouter(doc)
	})
	if specErr != nil {
		t.Fatalf("load api/openapi.yaml: %v", specErr)
	}
	return specRouter
}

// testAuth is the Authenticator of the tests: a request is logged in as the
// subject in header X-Test-Subject, admin iff X-Test-Role is admin.
type testAuth struct {
	mu      sync.Mutex
	logins  []string // returnTo of BeginLogin
	logouts int
	err     error // returned by Authenticate when set
}

var _ authz.Authenticator = (*testAuth)(nil)

func (a *testAuth) BeginLogin(_ context.Context, w http.ResponseWriter, returnTo string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.logins = append(a.logins, returnTo)
	http.SetCookie(w, &http.Cookie{Name: "login-state", Value: "s"})
	return "https://idp.example.com/authorize?state=s", nil
}

func (a *testAuth) CompleteLogin(_ context.Context, _ http.ResponseWriter, r *http.Request) (core.Principal, string, error) {
	if r.URL.Query().Get("code") == "" {
		return core.Principal{}, "", &errs.UnauthenticatedError{}
	}
	return core.Principal{Subject: "alice", Issuer: "https://idp.example.com", Role: core.RoleUser}, r.URL.Query().Get("returnTo"), nil
}

func (a *testAuth) Authenticate(_ context.Context, r *http.Request) (core.Principal, error) {
	if a.err != nil {
		return core.Principal{}, a.err
	}
	sub := r.Header.Get("X-Test-Subject")
	if sub == "" {
		return core.Principal{}, &errs.UnauthenticatedError{}
	}
	role := core.RoleUser
	if r.Header.Get("X-Test-Role") == "admin" {
		role = core.RoleAdmin
	}
	return core.Principal{Subject: sub, Issuer: "https://idp.example.com", DisplayName: strings.ToUpper(sub[:1]) + sub[1:], Role: role}, nil
}

func (a *testAuth) Logout(context.Context, http.ResponseWriter, *http.Request) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.logouts++
	return nil
}

// Test principals (docs/08 §4 fixtures: bob is the admin, alice a user).
var (
	asAlice = map[string]string{"X-Test-Subject": "alice"}
	asBob   = map[string]string{"X-Test-Subject": "bob", "X-Test-Role": "admin"}
	anon    = map[string]string{}
)

// testResolver is the EndpointResolver of the fixtures: both sides
// configured, one proxy instance.
func testResolver(t *testing.T) endpoints.EndpointResolver {
	t.Helper()
	e, err := endpoints.New(endpoints.Config{
		InternalBaseURL: "https://int.example.com", ExternalBaseURL: "https://api.example.com",
		Instances: []endpoints.ProxyInstance{{Name: "adc-inbound", Sides: []endpoints.Side{endpoints.SideInternal, endpoints.SideExternal},
			Ports: map[endpoints.Side]int{endpoints.SideInternal: 8080, endpoints.SideExternal: 8081}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// testGenerator is the generator core (C4) over the fake RuntimeAdapter and
// the fake secret store and the fake IngressGenerator.
func testGenerator(t *testing.T, e endpoints.EndpointResolver, a runtime.RuntimeAdapter) *generator.Generator {
	t.Helper()
	r, err := prompt.New(prompt.Config{})
	if err != nil {
		t.Fatal(err)
	}
	return generator.New(generator.Config{
		ConsoleNamespace: "adc-system", RuntimeNamespace: "adc-runtime",
		EgressURL: func(c string) string { return "http://adc-egress-" + c + ".adc-system.svc.cluster.local:8080" },
		CloneRoot: "/data/adc/repos", InboundUpstream: "http://adc-ingress.adc-system.svc.cluster.local:8080",
	}, r, e, generator.Backends{Runtime: a, Secrets: fakes.NewSecretStore(), Ingress: fakes.NewIngressGenerator()})
}

// testCatalog is the Anthropic-only model catalogue of the fixtures.
func testCatalog(t *testing.T) models.ModelCatalog {
	t.Helper()
	c, err := models.NewModelCatalog(models.Values{Providers: map[string]models.ProviderValues{
		"anthropic": {Models: []string{"claude-sonnet-4-5", "claude-opus-4-1"}, Fields: []models.FieldValues{
			{Name: "maxTokens", Type: models.FieldTypeInteger},
		}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// shippedDefaults are the chart's per-kind defaults (docs/05 §2.2.1):
// adminEdit for Model, Connection, GitRepository, Credential and Endpoint;
// Endpoints internal only.
func shippedDefaults() authz.KindDefaults {
	d := authz.KindDefaults{}
	for _, k := range []core.Kind{core.KindModel, core.KindConnection, core.KindGitRepository, core.KindCredential, core.KindEndpoint} {
		d[k] = authz.KindDefault{Permissions: core.Flags{AdminEdit: true}}
	}
	d[core.KindWorker] = authz.KindDefault{}
	d[core.KindPrompt] = authz.KindDefault{}
	e := d[core.KindEndpoint]
	e.Other = json.RawMessage(`{"internal":true,"external":false}`)
	d[core.KindEndpoint] = e
	return d
}

type harness struct {
	t        *testing.T
	auth     *testAuth
	store    *fakes.ObjectStore
	creds    *fakes.CredentialStore
	sessions *fakes.SessionReader
	server   *Server
	http     *httptest.Server
	router   routers.Router
}

func newHarness(t *testing.T, mods ...func(*Deps)) *harness {
	t.Helper()
	h := &harness{t: t, auth: &testAuth{}, store: fakes.NewObjectStore(), creds: fakes.NewCredentialStore(), router: openAPIRouter(t), sessions: fakes.NewSessionReader()}
	res, adapter := testResolver(t), fakes.NewRuntimeAdapter()
	d := Deps{
		Authenticator: h.auth, Policy: fakes.PermissivePolicyEngine{}, Store: h.store, Credentials: h.creds,
		Generator: testGenerator(t, res, adapter), Models: testCatalog(t), KindDefaults: shippedDefaults(),
		Endpoints: res, Runtime: adapter, Sessions: h.sessions, Settings: testSettings(),
		Secrets: SecretsConfig{StoreRef: v1alpha1.SecretStoreRef{Kind: "ClusterSecretStore", Name: "vault"}, RemoteKeyPrefix: "adc/credentials/"},
	}
	for _, m := range mods {
		m(&d)
	}
	s, err := New(d)
	if err != nil {
		t.Fatal(err)
	}
	h.server = s
	h.http = httptest.NewServer(s.Handler())
	t.Cleanup(h.http.Close)
	return h
}

// response is a completed response with its body read.
type response struct {
	*http.Response
	body []byte
}

func (r response) decode(t *testing.T, v any) {
	t.Helper()
	if err := json.Unmarshal(r.body, v); err != nil {
		t.Fatalf("decode %s: %v", r.body, err)
	}
}

func (r response) problem(t *testing.T) Problem {
	t.Helper()
	if ct := r.Header.Get("Content-Type"); ct != "application/problem+json" {
		t.Fatalf("Content-Type %q, want application/problem+json (body %s)", ct, r.body)
	}
	var p Problem
	r.decode(t, &p)
	return p
}

// do sends a request and validates the response against the OpenAPI
// document when the path is an operation of it. body is JSON-encoded unless
// it is a string or nil.
func (h *harness) do(method, path string, body any, headers map[string]string) response {
	h.t.Helper()
	var rd io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		rd = strings.NewReader(b)
	default:
		data, err := json.Marshal(b)
		if err != nil {
			h.t.Fatal(err)
		}
		rd = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, h.http.URL+path, rd)
	if err != nil {
		h.t.Fatal(err)
	}
	if rd != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		h.t.Fatal(err)
	}
	if err := h.validate(req, resp, data); err != nil {
		h.t.Errorf("%s %s -> %d does not match api/openapi.yaml: %v\nbody: %s", req.Method, req.URL.Path, resp.StatusCode, err, data)
	}
	return response{Response: resp, body: data}
}

// validate checks the response of an operation of api/openapi.yaml against
// the document (IT-API-08).
func (h *harness) validate(req *http.Request, resp *http.Response, body []byte) error {
	vreq := req.Clone(context.Background())
	vreq.URL.Scheme, vreq.URL.Host, vreq.Host = "", "", ""
	route, params, err := h.router.FindRoute(vreq)
	if err != nil {
		return nil // not an operation of the document (UI, unknown path, other method)
	}
	in := &openapi3filter.ResponseValidationInput{
		RequestValidationInput: &openapi3filter.RequestValidationInput{
			Request: vreq, PathParams: params, Route: route,
			Options: &openapi3filter.Options{ExcludeRequestBody: true},
		},
		Status: resp.StatusCode,
		Header: resp.Header,
		Options: &openapi3filter.Options{
			IncludeResponseStatus: true,
		},
	}
	in.SetBodyBytes(body)
	return openapi3filter.ValidateResponse(context.Background(), in)
}

// testSettings are the E2 values of the fixtures: the external side has a
// managed ingress and DNS, the internal side neither.
func testSettings() Settings {
	return Settings{
		ConsoleURL: "https://console.example.com", GitCloneRoot: "/data/adc/repos",
		Inbound: map[endpoints.Side]SideSettings{endpoints.SideExternal: {Ingress: true, DNS: true}},
	}
}
