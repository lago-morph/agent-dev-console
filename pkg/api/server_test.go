package api

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
)

// TestProblemMapping is IT-API-01: every typed error of package errs maps to
// its status and Problem code (docs/04 §4.1, §4.3.3), also when wrapped.
func TestProblemMapping(t *testing.T) {
	assoc := core.Association{Source: core.ObjectRef{Kind: core.KindWorker, Name: "review"},
		Target: core.ObjectRef{Kind: core.KindModel, Name: "alpha"}, Role: "model", AS: "AS-3", AdminRelate: true}
	cases := []struct {
		err    error
		status int
		code   ProblemCode
		check  func(t *testing.T, p Problem)
	}{
		{&errs.UnauthenticatedError{Cause: errors.New("expired")}, 401, codeUnauthenticated, nil},
		{&errs.ForbiddenError{Reasons: []errs.DenialReason{
			{Code: "adminRelate", Resource: assoc.Source, Association: &assoc},
			{Code: "adminEdit", Resource: assoc.Source},
		}}, 403, codeForbidden, func(t *testing.T, p Problem) {
			v := *p.Violations
			if len(v) != 2 || v[0].Reason != "adminRelate" || v[0].Association == nil ||
				v[0].Association.Target.Name != "alpha" || v[0].Association.Container.Name != "review" || v[1].Association != nil {
				t.Errorf("violations %+v", v)
			}
		}},
		{&errs.NotFoundError{Ref: core.ObjectRef{Kind: core.KindModel, Name: "x"}}, 404, codeNotFound, nil},
		{&errs.AlreadyExistsError{}, 409, codeAlreadyExists, nil},
		{&errs.MergeConflictError{Conflicts: []string{"a.yaml"}, ChangeCommit: "c1", TargetCommit: "t1"}, 409, codeMergeConflict, func(t *testing.T, p Problem) {
			m := p.MergeConflict
			if m == nil || (*m.Conflicts)[0] != "a.yaml" || *m.ChangeCommit != "c1" || *m.TargetCommit != "t1" {
				t.Errorf("mergeConflict %+v", m)
			}
		}},
		{&errs.InUseError{Contains: []core.ObjectRef{{Kind: core.KindModel, Name: "m"}}, Referrers: []core.ObjectRef{{Kind: core.KindWorker, Name: "w"}}}, 409, codeInUse, func(t *testing.T, p Problem) {
			if p.Contains == nil || (*p.Contains)[0].Name != "m" || p.Referrers == nil || (*p.Referrers)[0].Kind != "Worker" {
				t.Errorf("contains %v referrers %v", p.Contains, p.Referrers)
			}
		}},
		{&errs.PreconditionRequiredError{Field: "X-ADC-Base-Commit"}, 428, codePreconditionRequired, nil},
		{&errs.ValidationError{Fields: []errs.FieldError{{Path: "spec.text", Code: errs.CodePromptTooLarge, Message: "too large"}}}, 422, codeValidation, func(t *testing.T, p Problem) {
			if p.FieldErrors == nil || *(*p.FieldErrors)[0].Code != errs.CodePromptTooLarge || p.MergeConflict != nil {
				t.Errorf("fieldErrors %+v mergeConflict %+v", p.FieldErrors, p.MergeConflict)
			}
		}},
		{&errs.ValidationError{Fields: []errs.FieldError{{Code: errs.CodeMergeValidationFailed}}, ChangeCommit: "c2", TargetCommit: "t2"}, 422, codeValidation, func(t *testing.T, p Problem) {
			if p.MergeConflict == nil || *p.MergeConflict.ChangeCommit != "c2" || *p.MergeConflict.TargetCommit != "t2" || len(*p.MergeConflict.Conflicts) != 0 {
				t.Errorf("mergeConflict %+v", p.MergeConflict)
			}
		}},
		{&errs.UnsupportedError{Feature: "x"}, 422, codeUnsupportedByRuntime, nil},
		{&errs.UnavailableError{Dependency: errs.DependencyGit}, 503, codeGitUnavailable, nil},
		{&errs.UnavailableError{Dependency: errs.DependencyKubernetes}, 503, codeKubernetesUnavailable, nil},
		{&errs.UnavailableError{Dependency: errs.DependencySecretStore}, 503, codeSecretStoreUnavailable, nil},
		{&errs.UnavailableError{Dependency: errs.DependencyIDP}, 503, codeIDPUnavailable, nil},
		{&errs.UnavailableError{Dependency: errs.DependencyRuntime}, 503, codeInternal, nil},
		{&errs.TimeoutError{Op: "push"}, 504, codeTimeout, nil},
		{&errs.RuntimeRejectedError{Code: "x"}, 500, codeInternal, nil},
		{errors.New("boom"), 500, codeInternal, func(t *testing.T, p Problem) {
			if strings.Contains(*p.Detail, "boom") {
				t.Errorf("detail leaks the internal error: %q", *p.Detail)
			}
		}},
	}
	for _, c := range cases {
		for _, err := range []error{c.err, fmt.Errorf("wrapped: %w", c.err)} {
			t.Run(fmt.Sprintf("%T", err), func(t *testing.T) {
				s := &Server{log: discardLogger()}
				w := httptest.NewRecorder()
				s.writeError(w, httptest.NewRequest("GET", "/api/v1/models/x", nil), err)
				if w.Code != c.status {
					t.Fatalf("status %d, want %d", w.Code, c.status)
				}
				p := response{Response: w.Result(), body: w.Body.Bytes()}.problem(t)
				if p.Code != c.code || p.Status != c.status || p.Type != problemTypeBase+string(c.code) ||
					p.Title == "" || p.TraceId == "" || p.Instance == nil || *p.Instance != "/api/v1/models/x" {
					t.Errorf("problem %+v", p)
				}
				if c.check != nil {
					c.check(t, p)
				}
			})
		}
	}
}

func TestRetryAfter(t *testing.T) {
	s := &Server{log: discardLogger()}
	w := httptest.NewRecorder()
	s.writeError(w, httptest.NewRequest("GET", "/api/v1/models", nil), &errs.UnavailableError{Dependency: errs.DependencyGit, RetryAfter: 1500 * time.Millisecond})
	if got := w.Header().Get("Retry-After"); got != "2" {
		t.Errorf("Retry-After %q, want 2", got)
	}
}

// TestResponsesValidate exercises the harness: the responses of the
// skeleton validate against api/openapi.yaml (IT-API-08), and an operation
// no bead has implemented yet answers a valid 501 Problem.
func TestResponsesValidate(t *testing.T) {
	h := newHarness(t)
	for _, c := range []struct {
		method, path string
		headers      map[string]string
		status       int
	}{
		{"GET", "/api/v1/me", asAlice, 200},
		{"GET", "/api/v1/me", anon, 401},
		{"GET", "/api/v1/workers/does-not-matter/referrers", asBob, 501},
		{"POST", "/auth/logout", nil, 204},
	} {
		if r := h.do(c.method, c.path, nil, c.headers); r.StatusCode != c.status {
			t.Errorf("%s %s: status %d, want %d (%s)", c.method, c.path, r.StatusCode, c.status, r.body)
		}
	}
}

// TestHarnessRejectsInvalidResponses makes sure the harness validation is
// on: responses that break the document are reported.
func TestHarnessRejectsInvalidResponses(t *testing.T) {
	h := newHarness(t)
	req := httptest.NewRequest("GET", "/api/v1/me", nil)
	for _, c := range []struct {
		status int
		ct     string
		body   string
	}{
		{200, "application/json", `{"issuer":"i","role":"admin"}`},              // subject missing
		{200, "application/json", `{"subject":"s","issuer":"i","role":"root"}`}, // role not in the enum
		{418, "application/problem+json", `{"type":"t","title":"t","status":418,"code":"teapot","traceId":"x"}`},
	} {
		resp := &http.Response{StatusCode: c.status, Header: http.Header{"Content-Type": {c.ct}}}
		if err := h.validate(req, resp, []byte(c.body)); err == nil {
			t.Errorf("%d %s: accepted", c.status, c.body)
		}
	}
	ok := &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}}
	if err := h.validate(req, ok, []byte(`{"subject":"s","issuer":"i","role":"user"}`)); err != nil {
		t.Errorf("valid response rejected: %v", err)
	}
}

func TestUnauthenticated401(t *testing.T) {
	h := newHarness(t)
	// 401 comes first, before the 428 of a missing X-ADC-Base-Commit and
	// before any 404 (docs/07 IT-PM-08).
	for _, c := range []struct{ method, path string }{
		{"GET", "/api/v1/me"},
		{"GET", "/api/v1/workers"},
		{"POST", "/api/v1/workers"},
		{"GET", "/api/v1/no-such-thing"},
	} {
		r := h.do(c.method, c.path, nil, anon)
		if r.StatusCode != 401 || r.problem(t).Code != codeUnauthenticated {
			t.Errorf("%s %s: %d %s", c.method, c.path, r.StatusCode, r.body)
		}
	}
	h.auth.err = &errs.UnavailableError{Dependency: errs.DependencyIDP}
	if r := h.do("GET", "/api/v1/me", nil, asAlice); r.StatusCode != 503 || r.problem(t).Code != codeIDPUnavailable {
		t.Errorf("IdP down: %d %s", r.StatusCode, r.body)
	}
}

func TestBaseCommitRequired428(t *testing.T) {
	h := newHarness(t)
	for _, c := range []struct{ method, path string }{
		{"POST", "/api/v1/workers"},
		{"PUT", "/api/v1/models/m"},
		{"PATCH", "/api/v1/prompts/p"},
		{"DELETE", "/api/v1/endpoints/e"},
		{"PUT", "/api/v1/connections/c/flags"},
		{"PUT", "/api/v1/credentials/c/value"},
	} {
		r := h.do(c.method, c.path, "{}", asBob)
		if r.StatusCode != 428 || r.problem(t).Code != codePreconditionRequired {
			t.Errorf("%s %s: %d %s", c.method, c.path, r.StatusCode, r.body)
		}
	}
}

func TestMe(t *testing.T) {
	h := newHarness(t)
	var me Me
	r := h.do("GET", "/api/v1/me", nil, asBob)
	r.decode(t, &me)
	if me.Subject != "bob" || me.Role != "admin" || me.Issuer == "" || me.DisplayName == nil || *me.DisplayName != "Bob" {
		t.Errorf("me %+v", me)
	}
	h.do("GET", "/api/v1/me", nil, asAlice).decode(t, &me)
	if me.Subject != "alice" || me.Role != "user" {
		t.Errorf("me %+v", me)
	}
}

func TestNoStore(t *testing.T) {
	h := newHarness(t, func(d *Deps) { d.UI = fstest.MapFS{"index.html": {Data: []byte("<html></html>")}} })
	for _, c := range []struct {
		path    string
		headers map[string]string
	}{
		{"/api/v1/me", asAlice}, {"/api/v1/me", anon}, {"/api/v1/nothing", asAlice}, {"/", nil}, {"/auth/login", nil},
	} {
		if got := h.do("GET", c.path, nil, c.headers).Header.Get("Cache-Control"); got != "no-store" {
			t.Errorf("GET %s: Cache-Control %q", c.path, got)
		}
	}
}

// TestNoInvocationRoutes is IT-API-24: the console serves no invocation,
// template or webhook routes (docs/00 §13.6).
func TestNoInvocationRoutes(t *testing.T) {
	h := newHarness(t)
	for _, c := range []struct{ method, path string }{
		{"POST", "/api/v1/workers/w/runtime-agents/m/invocations"},
		{"GET", "/api/v1/invocations/i"},
		{"GET", "/api/v1/invocations/i/events"},
		{"POST", "/api/v1/invocations/i:cancel"},
		{"GET", "/api/v1/workers/w/invocations"},
		{"GET", "/api/v1/templates"},
		{"POST", "/webhooks/github"},
		{"POST", "/internal/a2a/push/t"},
		{"POST", "/hooks/gitops"},
	} {
		r := h.do(c.method, c.path, nil, asBob)
		if r.StatusCode != 404 {
			t.Errorf("%s %s: %d, want 404", c.method, c.path, r.StatusCode)
		}
	}
}

func TestMethodNotAllowed(t *testing.T) {
	h := newHarness(t)
	r := h.do("POST", "/api/v1/models/providers", nil, asBob)
	if r.StatusCode != 405 || r.Header.Get("Allow") == "" {
		t.Fatalf("%d Allow=%q %s", r.StatusCode, r.Header.Get("Allow"), r.body)
	}
	if !strings.Contains(r.Header.Get("Allow"), "GET") {
		t.Errorf("Allow %q", r.Header.Get("Allow"))
	}
	r.problem(t)
}

func TestLoginLogout(t *testing.T) {
	h := newHarness(t)
	r := h.do("GET", "/auth/login?returnTo=/workers/review", nil, nil)
	if r.StatusCode != 302 || !strings.HasPrefix(r.Header.Get("Location"), "https://idp.example.com/") || len(r.Cookies()) == 0 {
		t.Errorf("login: %d %v", r.StatusCode, r.Header)
	}
	for _, bad := range []string{"https://evil.example.com/", "//evil.example.com/", "/\\evil.example.com"} {
		h.do("GET", "/auth/login?returnTo="+bad, nil, nil)
	}
	if got := h.auth.logins; len(got) != 4 || got[0] != "/workers/review" || got[1] != "/" || got[2] != "/" || got[3] != "/" {
		t.Errorf("returnTo given to BeginLogin: %q", got)
	}
	r = h.do("GET", "/auth/callback?code=c&returnTo=/workers/review", nil, nil)
	if r.StatusCode != 302 || r.Header.Get("Location") != "/workers/review" {
		t.Errorf("callback: %d %q", r.StatusCode, r.Header.Get("Location"))
	}
	r = h.do("GET", "/auth/callback?code=c&returnTo=//evil.example.com", nil, nil)
	if r.Header.Get("Location") != "/" {
		t.Errorf("callback to another host: %q", r.Header.Get("Location"))
	}
	if r = h.do("GET", "/auth/callback", nil, nil); r.StatusCode != 401 || r.problem(t).Code != codeUnauthenticated {
		t.Errorf("failed callback: %d %s", r.StatusCode, r.body)
	}
	if r = h.do("POST", "/auth/logout", nil, asAlice); r.StatusCode != 204 || h.auth.logouts != 1 {
		t.Errorf("logout: %d, %d logouts", r.StatusCode, h.auth.logouts)
	}
}

func TestServeUI(t *testing.T) {
	ui := fstest.MapFS{
		"index.html":    {Data: []byte("<html>index</html>")},
		"assets/app.js": {Data: []byte("console.log(1)")},
	}
	h := newHarness(t, func(d *Deps) { d.UI = ui })
	for path, want := range map[string]string{
		"/":              "<html>index</html>",
		"/workers/a":     "<html>index</html>",
		"/assets/app.js": "console.log(1)",
	} {
		r := h.do("GET", path, nil, nil)
		if r.StatusCode != 200 || string(r.body) != want {
			t.Errorf("GET %s: %d %q", path, r.StatusCode, r.body)
		}
	}
	if r := h.do("GET", "/auth/nothing", nil, nil); r.StatusCode != 404 {
		t.Errorf("unknown /auth path: %d", r.StatusCode)
	}
	if r := newHarness(t).do("GET", "/", nil, nil); r.StatusCode != 404 {
		t.Errorf("no UI: %d", r.StatusCode)
	}
}

func TestHealth(t *testing.T) {
	notReady := errors.New("cloning")
	srv := httptest.NewServer(HealthHandler(func() error { return notReady }))
	defer srv.Close()
	get := func(p string) int {
		resp, err := http.Get(srv.URL + p)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		return resp.StatusCode
	}
	if get("/healthz") != 200 || get("/readyz") != 503 {
		t.Error("before ready")
	}
	notReady = nil
	if get("/readyz") != 200 {
		t.Error("after ready")
	}
}

func discardLogger() *slog.Logger { return slog.New(slog.DiscardHandler) }
