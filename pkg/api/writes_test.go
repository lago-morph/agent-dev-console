package api

import (
	"context"
	"strings"
	"testing"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/authz"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
	"github.com/lago-morph/agent-dev-console/pkg/storage"
	"github.com/lago-morph/agent-dev-console/pkg/storage/validate"
)

// headCommit is the head of the store, the X-ADC-Commit a page would have.
func (h *harness) headCommit() string {
	h.t.Helper()
	s, err := h.store.Head(context.Background())
	if err != nil {
		h.t.Fatal(err)
	}
	return string(s.Commit())
}

// write sends a write with X-ADC-Base-Commit base ("" = the current head).
func (h *harness) write(method, path string, body any, base string, who map[string]string) response {
	h.t.Helper()
	if base == "" {
		base = h.headCommit()
	}
	hdr := map[string]string{"X-ADC-Base-Commit": base}
	for k, v := range who {
		hdr[k] = v
	}
	return h.do(method, path, body, hdr)
}

// stored returns the stored record of ref at the head.
func (h *harness) stored(ref core.ObjectRef) *storage.Record {
	h.t.Helper()
	s, err := h.store.Head(context.Background())
	if err != nil {
		h.t.Fatal(err)
	}
	o, ok := s.Get(ref)
	if !ok {
		h.t.Fatalf("%v not stored", ref)
	}
	so, _ := storedOf(o)
	return so.(*object).Record
}

func expect(t *testing.T, r response, status int, code ProblemCode) Problem {
	t.Helper()
	if r.StatusCode != status {
		t.Fatalf("status %d, want %d: %s", r.StatusCode, status, r.body)
	}
	if code == "" {
		return Problem{}
	}
	p := r.problem(t)
	if p.Code != code {
		t.Fatalf("code %s, want %s: %s", p.Code, code, r.body)
	}
	return p
}

func hasFieldCode(p Problem, code, path string) bool {
	if p.FieldErrors == nil {
		return false
	}
	for _, f := range *p.FieldErrors {
		if f.Code != nil && *f.Code == code && (path == "" || (f.Path != nil && *f.Path == path)) {
			return true
		}
	}
	return false
}

// creates are API bodies of one object of every kind, in dependency order.
var creates = []struct {
	plural string
	body   string
}{
	{"credentials", `{"metadata":{"name":"anthropic-key"},"spec":{"type":"api-key","description":"key"},"value":{"data":"sk-test-1"}}`},
	{"credentials", `{"metadata":{"name":"ep-token"},"spec":{"type":"bearer-token"},"value":{"data":"tok-1"}}`},
	{"models", `{"metadata":{"name":"alpha"},"spec":{"provider":"anthropic","modelId":"claude-sonnet-4-5","baseUrl":"https://api.anthropic.com","credentialRef":{"name":"anthropic-key"},"fields":{"maxTokens":1024}}}`},
	{"prompts", `{"metadata":{"name":"base"},"spec":{"text":"You review code."}}`},
	{"connections", `{"metadata":{"name":"github-api"},"spec":{"egress":{"origins":[{"name":"api","origin":"https://api.github.com","rules":[{"path":"/repos","methods":["GET"]}]}]}}}`},
	{"gitrepositories", `{"metadata":{"name":"repo"},"spec":{"url":"https://github.com/example/repo","auth":{"scheme":"bearer","secretRef":{"name":"git-token","key":"token"}}}}`},
	{"endpoints", `{"metadata":{"name":"ep-bearer"},"spec":{"type":"bearer-token","credentialRef":{"name":"ep-token"}}}`},
	{"workers", `{"metadata":{"name":"review"},"spec":{"systemPrompt":[{"promptRef":{"name":"base"}},{"text":"Be brief."}],"modelRefs":[{"name":"alpha"}],"connectionRefs":[{"name":"github-api"}],"gitRepositoryRefs":[{"name":"repo"}],"endpointRefs":[{"name":"ep-bearer"}]}}`},
}

func createAll(t *testing.T, h *harness) {
	t.Helper()
	for _, c := range creates {
		r := h.write("POST", "/api/v1/"+c.plural, c.body, "", asBob)
		if r.StatusCode != 201 {
			t.Fatalf("create %s: %d %s", c.plural, r.StatusCode, r.body)
		}
	}
}

func TestCreateReplacePatchDelete(t *testing.T) {
	h := newHarness(t)
	commits := map[string]bool{h.headCommit(): true}
	for _, c := range creates {
		r := h.write("POST", "/api/v1/"+c.plural, c.body, "", asBob)
		expect(t, r, 201, "")
		name := bodyName([]byte(c.body))
		if r.Header.Get("Location") != "/api/v1/"+c.plural+"/"+name {
			t.Errorf("Location %q", r.Header.Get("Location"))
		}
		commit := r.Header.Get("X-ADC-Commit")
		if commit == "" || commits[commit] || commit != h.headCommit() {
			t.Errorf("create %s: commit %q is not a new head", name, commit)
		}
		commits[commit] = true
		var res genericResource
		r.decode(t, &res)
		if res.Metadata.Name != name || res.Metadata.Commit != commit {
			t.Errorf("create %s: %+v", name, res.Metadata)
		}
	}
	// The Worker's commit carries its generated manifests (D-Q-44).
	if gen := h.store.Generated(core.CommitSHA(h.headCommit())); len(gen) == 0 {
		t.Error("no generated manifests in the Worker's commit")
	}
	var w genericResource
	h.do("GET", "/api/v1/workers/review", nil, asAlice).decode(t, &w)
	if got := string(mustJSON(t, w.Spec["modelRefs"])); got != `[{"name":"alpha"}]` {
		t.Errorf("worker modelRefs %s", got)
	}

	// PUT replaces the spec; PATCH merges into it.
	r := h.write("PUT", "/api/v1/prompts/base", `{"metadata":{"name":"base"},"spec":{"text":"New text.","description":"d"}}`, "", asAlice)
	expect(t, r, 200, "")
	var p genericResource
	r.decode(t, &p)
	if p.Spec["text"] != "New text." || p.Spec["description"] != "d" || r.Header.Get("X-ADC-Commit") != h.headCommit() {
		t.Errorf("PUT prompt: %v", p.Spec)
	}
	r = h.write("PATCH", "/api/v1/prompts/base", `{"spec":{"description":null}}`, "", asAlice)
	expect(t, r, 200, "")
	var patched genericResource
	r.decode(t, &patched)
	if patched.Spec["text"] != "New text." || patched.Spec["description"] != nil {
		t.Errorf("PATCH prompt: %v", patched.Spec)
	}

	// Empty the Worker, then delete everything (a deletable object holds no
	// relationship, docs/00 §20.3).
	expect(t, h.write("PUT", "/api/v1/workers/review", `{"metadata":{"name":"review"},"spec":{}}`, "", asBob), 200, "")
	for i := len(creates) - 1; i >= 0; i-- {
		c := creates[i]
		if c.plural == "models" || c.plural == "endpoints" {
			// Their credential relationships go first.
			var body string
			if c.plural == "models" {
				body = `{"spec":{"credentialRef":null,"secretRef":{"name":"k","key":"v"}}}`
			} else {
				body = `{"spec":{"type":"open","credentialRef":null}}`
			}
			expect(t, h.write("PATCH", "/api/v1/"+c.plural+"/"+bodyName([]byte(c.body)), body, "", asBob), 200, "")
		}
		r := h.write("DELETE", "/api/v1/"+c.plural+"/"+bodyName([]byte(c.body)), nil, "", asBob)
		expect(t, r, 200, "")
		if r.Header.Get("X-ADC-Commit") != h.headCommit() {
			t.Errorf("delete %s: X-ADC-Commit %q", c.plural, r.Header.Get("X-ADC-Commit"))
		}
	}
	for _, kind := range storage.Kinds {
		if l := h.do("GET", "/api/v1/"+storage.KindPlural(kind), nil, asAlice).list(t); len(l.Items) != 0 {
			t.Errorf("%s left: %s", kind, names(l))
		}
	}
	expect(t, h.write("DELETE", "/api/v1/prompts/base", nil, "", asBob), 404, codeNotFound)
	expect(t, h.write("PUT", "/api/v1/prompts/base", `{"metadata":{"name":"base"},"spec":{"text":"x"}}`, "", asBob), 404, codeNotFound)
}

// The remote key of a new Credential is secrets.remoteKeyPrefix + id: the
// prefix holds the whole key path (adc-eye.10), e.g. a store without "/" in
// its key names.
func TestCredentialRemoteKeyIsPrefixPlusID(t *testing.T) {
	h := newHarness(t, func(d *Deps) { d.Secrets.RemoteKeyPrefix = "adc-credentials-" })
	createAll(t, h)
	c := h.stored(core.ObjectRef{Kind: core.KindCredential, Name: "anthropic-key"})
	if got := c.Spec.(*v1alpha1.CredentialSpec).Source.RemoteRef.Key; got != "adc-credentials-"+c.ID {
		t.Errorf("remote key %q, want %q", got, "adc-credentials-"+c.ID)
	}
}

func TestCreateDefaultsAndKeptFields(t *testing.T) {
	h := newHarness(t)
	createAll(t, h)
	// Kind defaults: flags of defaults.<kind>, Endpoint sides from
	// defaults.endpoint (docs/04 §3.2 step 4).
	var e genericResource
	h.do("GET", "/api/v1/endpoints/ep-bearer", nil, asAlice).decode(t, &e)
	if !e.Flags.AdminEdit || e.Flags.AdminConnect || e.Spec["internal"] != true || e.Spec["external"] != false {
		t.Errorf("endpoint defaults: flags %+v spec %v", e.Flags, e.Spec)
	}
	var wk genericResource
	h.do("GET", "/api/v1/workers/review", nil, asAlice).decode(t, &wk)
	if wk.Flags.AdminEdit || wk.Flags.AdminConnect {
		t.Errorf("worker flags %+v", wk.Flags)
	}
	// Credential: source set by the console from secrets.*, never shown.
	c := h.stored(core.ObjectRef{Kind: core.KindCredential, Name: "anthropic-key"})
	cs := c.Spec.(*v1alpha1.CredentialSpec)
	if cs.Source.RemoteRef.Key != "adc/credentials/"+c.ID || cs.Source.RemoteRef.StoreRef.Name != "vault" {
		t.Errorf("credential source %+v", cs.Source)
	}
	// valueVersion in a write is ignored (R0 R-g), source and valueVersion
	// are kept on update.
	cs.ValueVersion = 3
	expect(t, h.write("PUT", "/api/v1/credentials/anthropic-key",
		`{"metadata":{"name":"anthropic-key"},"spec":{"type":"api-key","valueVersion":99,"description":"new"}}`, "", asBob), 200, "")
	c2 := h.stored(core.ObjectRef{Kind: core.KindCredential, Name: "anthropic-key"}).Spec.(*v1alpha1.CredentialSpec)
	if c2.Source != cs.Source || c2.Description != "new" || c2.ValueVersion == 99 {
		t.Errorf("after update: %+v", c2)
	}
	// Egress rules get ids (DM-INV-17).
	conn := h.stored(core.ObjectRef{Kind: core.KindConnection, Name: "github-api"}).Spec.(*v1alpha1.ConnectionSpec)
	if conn.Egress.Origins[0].Rules[0].ID != "r1" {
		t.Errorf("rule id %q", conn.Egress.Origins[0].Rules[0].ID)
	}
	// Flags given explicitly; spec.permissions must agree.
	r := h.write("POST", "/api/v1/prompts", `{"metadata":{"name":"p2"},"flags":{"adminEdit":true,"adminConnect":true},"spec":{"text":"x"}}`, "", asBob)
	var p genericResource
	r.decode(t, &p)
	if !p.Flags.AdminEdit || !p.Flags.AdminConnect {
		t.Errorf("explicit flags: %+v", p.Flags)
	}
	pr := expect(t, h.write("POST", "/api/v1/prompts", `{"metadata":{"name":"p3"},"flags":{"adminEdit":true,"adminConnect":true},"spec":{"text":"x","permissions":{"adminEdit":false,"adminConnect":true}}}`, "", asBob), 422, codeValidation)
	if !hasFieldCode(pr, CodeFlagsMismatch, "spec.permissions") {
		t.Errorf("%+v", pr.FieldErrors)
	}
}

// TestUnknownField422 is IT-API-02: unknown and withdrawn fields are
// rejected (docs/04 §3.2 step 2).
func TestUnknownField422(t *testing.T) {
	h := newHarness(t)
	createAll(t, h)
	for _, body := range []string{
		`{"metadata":{"name":"w2"},"spec":{"invocationMode":"sync"}}`,
		`{"metadata":{"name":"w2"},"spec":{"runtime":"kagent"}}`,
		`{"metadata":{"name":"w2"},"spec":{"harnessProfile":"x"}}`,
		`{"metadata":{"name":"w2"},"status":{},"spec":{}}`,
		`{"metadata":{"name":"w2","uid":"x"},"spec":{}}`,
		`{"metadata":{"name":"w2"},"spec":{"modelRefs":[{"name":"alpha","weight":1}]}}`,
	} {
		p := expect(t, h.write("POST", "/api/v1/workers", body, "", asBob), 422, codeValidation)
		if !hasFieldCode(p, errs.CodeInvalidSpec, "") {
			t.Errorf("%s: %+v", body, p.FieldErrors)
		}
	}
	if l := h.do("GET", "/api/v1/workers", nil, asBob).list(t); len(l.Items) != 1 {
		t.Errorf("workers %s", names(l))
	}
}

func TestValidationErrors(t *testing.T) {
	h := newHarness(t)
	createAll(t, h)
	for _, c := range []struct {
		path, body, code, field string
	}{
		{"/api/v1/workers", `{"metadata":{"name":"w2"},"spec":{"modelRefs":[{"name":"nope"}]}}`, "ReferenceNotFound", "spec.modelRefs[0]"},
		{"/api/v1/workers", `{"metadata":{"name":"w2"},"spec":{"systemPrompt":[{"text":"a"},{"promptRef":{"name":"nope"}}]}}`, "ReferenceNotFound", "spec.systemPrompt[1].promptRef"},
		{"/api/v1/workers", `{"metadata":{"name":"Bad_Name"},"spec":{}}`, CodeInvalidName, "metadata.name"},
		{"/api/v1/workers", `{"metadata":{"name":"w2","labels":{"a":"b"}},"spec":{}}`, CodeLabelsUnsupported, "metadata.labels"},
		{"/api/v1/workers", `{"metadata":{"name":"w2"}}`, CodeRequired, "spec"},
		{"/api/v1/models", `{"metadata":{"name":"providers"},"spec":{"provider":"anthropic","modelId":"claude-sonnet-4-5","baseUrl":"https://a.example.com","secretRef":{"name":"a","key":"b"}}}`, errs.CodeReservedName, "metadata.name"},
		{"/api/v1/models", `{"metadata":{"name":"beta"},"spec":{"provider":"anthropic","modelId":"gpt-9","baseUrl":"https://a.example.com","secretRef":{"name":"a","key":"b"}}}`, errs.CodeModelNotAvailable, ""},
		{"/api/v1/models", `{"metadata":{"name":"beta"},"spec":{"provider":"anthropic","modelId":"claude-sonnet-4-5","baseUrl":"https://a.example.com","secretRef":{"name":"a","key":"b"},"fields":{"seed":1}}}`, errs.CodeFieldNotAvailable, ""},
		{"/api/v1/endpoints", `{"metadata":{"name":"healthz"},"spec":{"type":"open"}}`, errs.CodeReservedName, "metadata.name"},
	} {
		p := expect(t, h.write("POST", c.path, c.body, "", asBob), 422, codeValidation)
		if !hasFieldCode(p, c.code, c.field) {
			t.Errorf("%s: want %s at %q, got %s", c.body, c.code, c.field, mustJSON(t, p.FieldErrors))
		}
	}
	// An empty Model field is not stored (docs/00 §19.4).
	expect(t, h.write("POST", "/api/v1/models", `{"metadata":{"name":"beta"},"spec":{"provider":"anthropic","modelId":"claude-sonnet-4-5","baseUrl":"https://a.example.com","secretRef":{"name":"a","key":"b"},"fields":{"maxTokens":""}}}`, "", asBob), 201, "")
	if f := h.stored(core.ObjectRef{Kind: core.KindModel, Name: "beta"}).Spec.(*v1alpha1.ModelSpec).Fields; len(f) != 0 {
		t.Errorf("fields stored: %v", f)
	}
	// Runtime Agent id collision across Workers (DM-INV-05): Worker a-b +
	// Model c and Worker a + Model b-c.
	for _, b := range []string{
		`{"metadata":{"name":"c"},"spec":{"provider":"anthropic","modelId":"claude-sonnet-4-5","baseUrl":"https://a.example.com","secretRef":{"name":"a","key":"b"}}}`,
		`{"metadata":{"name":"b-c"},"spec":{"provider":"anthropic","modelId":"claude-sonnet-4-5","baseUrl":"https://a.example.com","secretRef":{"name":"a","key":"b"}}}`,
	} {
		expect(t, h.write("POST", "/api/v1/models", b, "", asBob), 201, "")
	}
	expect(t, h.write("POST", "/api/v1/workers", `{"metadata":{"name":"a-b"},"spec":{"modelRefs":[{"name":"c"}]}}`, "", asBob), 201, "")
	p := expect(t, h.write("POST", "/api/v1/workers", `{"metadata":{"name":"a"},"spec":{"modelRefs":[{"name":"b-c"}]}}`, "", asBob), 422, codeValidation)
	if !hasFieldCode(p, "RuntimeAgentNameCollision", "") {
		t.Errorf("collision: %s", mustJSON(t, p.FieldErrors))
	}
	expect(t, h.write("POST", "/api/v1/workers", `{"metadata":{"name":"w9"},"spec":{}}`, "0000000000000000000000000000000000000000", asBob), 422, codeValidation)
}

// TestDuplicateName409 is IT-API-50 for creates.
func TestDuplicateName409(t *testing.T) {
	h := newHarness(t)
	createAll(t, h)
	expect(t, h.write("POST", "/api/v1/prompts", `{"metadata":{"name":"base"},"spec":{"text":"x"}}`, "", asBob), 409, codeAlreadyExists)
	// Another kind may use the name.
	expect(t, h.write("POST", "/api/v1/workers", `{"metadata":{"name":"base"},"spec":{}}`, "", asBob), 201, "")
}

// TestRename is IT-API-55: a rename keeps the id and every reference;
// renaming onto an existing name is 422.
func TestRename(t *testing.T) {
	h := newHarness(t)
	createAll(t, h)
	id := h.stored(core.ObjectRef{Kind: core.KindModel, Name: "alpha"}).ID
	r := h.write("PATCH", "/api/v1/models/alpha", `{"metadata":{"name":"gamma"}}`, "", asBob)
	expect(t, r, 200, "")
	if got := h.stored(core.ObjectRef{Kind: core.KindModel, Name: "gamma"}).ID; got != id {
		t.Errorf("id changed: %s -> %s", id, got)
	}
	var w genericResource
	h.do("GET", "/api/v1/workers/review", nil, asAlice).decode(t, &w)
	if got := string(mustJSON(t, w.Spec["modelRefs"])); got != `[{"name":"gamma"}]` {
		t.Errorf("worker follows the rename: %s", got)
	}
	expect(t, h.do("GET", "/api/v1/models/alpha", nil, asAlice), 404, codeNotFound)
	expect(t, h.write("POST", "/api/v1/prompts", `{"metadata":{"name":"other"},"spec":{"text":"y"}}`, "", asBob), 201, "")
	pr := expect(t, h.write("PUT", "/api/v1/prompts/other", `{"metadata":{"name":"base"},"spec":{"text":"y"}}`, "", asBob), 422, codeValidation)
	if !hasFieldCode(pr, validate.CodeNameTaken, "metadata.name") {
		t.Errorf("%s", mustJSON(t, pr.FieldErrors))
	}
}

// TestDeleteInUse409 is IT-API-35 / IT-API-54: an object that holds or is
// held by a relationship cannot be deleted, by admins either; the problem
// names both sides.
func TestDeleteInUse409(t *testing.T) {
	h := newHarness(t, func(d *Deps) { d.Policy = adminEditPolicy{} })
	createAll(t, h)
	p := expect(t, h.write("DELETE", "/api/v1/models/alpha", nil, "", asBob), 409, codeInUse)
	if got := mustJSON(t, p.Contains); string(got) != `[{"kind":"Credential","name":"anthropic-key"}]` {
		t.Errorf("contains %s", got)
	}
	if got := mustJSON(t, p.Referrers); string(got) != `[{"kind":"Worker","name":"review"}]` {
		t.Errorf("referrers %s", got)
	}
	p = expect(t, h.write("DELETE", "/api/v1/workers/review", nil, "", asAlice), 409, codeInUse)
	if len(*p.Contains) != 5 || len(*p.Referrers) != 0 {
		t.Errorf("worker: contains %v referrers %v", p.Contains, p.Referrers)
	}
	// adminEdit is checked first: a user gets 403, not 409.
	expect(t, h.write("DELETE", "/api/v1/models/alpha", nil, "", asAlice), 403, codeForbidden)
}

// TestMergeConflict409 is IT-API-53 against the fake store (per-object
// merge): a second edit from the same base conflicts.
func TestMergeConflict409(t *testing.T) {
	h := newHarness(t)
	createAll(t, h)
	base := h.headCommit()
	expect(t, h.write("PUT", "/api/v1/prompts/base", `{"metadata":{"name":"base"},"spec":{"text":"one"}}`, base, asAlice), 200, "")
	p := expect(t, h.write("PUT", "/api/v1/prompts/base", `{"metadata":{"name":"base"},"spec":{"text":"two"}}`, base, asAlice), 409, codeMergeConflict)
	if p.MergeConflict == nil || *p.MergeConflict.ChangeCommit == "" || *p.MergeConflict.TargetCommit != h.headCommit() {
		t.Errorf("mergeConflict %s", mustJSON(t, p.MergeConflict))
	}
	// A change of another object from the same base merges.
	expect(t, h.write("PATCH", "/api/v1/workers/review", `{"spec":{"description":"x"}}`, base, asAlice), 200, "")
}

// fixedDenial denies every change with four reasons, to show that all of
// them reach the response in order (IT-PM-03).
type fixedDenial struct{ adminEditPolicy }

func (fixedDenial) AuthorizeChange(core.Principal, core.Object, core.Object, authz.TargetFlags) authz.Decision {
	w := core.ObjectRef{Kind: core.KindWorker, Name: "review"}
	a := func(kind core.Kind, name, role, as string) *core.Association {
		return &core.Association{Source: w, Target: core.ObjectRef{Kind: kind, Name: name}, Role: role, AS: as}
	}
	return authz.Decision{Reasons: []authz.DenialReason{
		{Code: authz.ReasonAdminConnect, Resource: core.ObjectRef{Kind: core.KindEndpoint, Name: "api"}, Association: a(core.KindEndpoint, "api", "endpoint", "AS-11")},
		{Code: authz.ReasonAdminConnect, Resource: core.ObjectRef{Kind: core.KindModel, Name: "fable"}, Association: a(core.KindModel, "fable", "model", "AS-3")},
		{Code: authz.ReasonAdminEdit, Resource: w},
		{Code: authz.ReasonAdminRelate, Resource: w, Association: a(core.KindModel, "alpha", "model", "AS-3")},
	}}
}

// TestForbiddenAllViolations is IT-PM-03: every violation is returned, in
// the PolicyEngine's order, with the traceId.
func TestForbiddenAllViolations(t *testing.T) {
	h := newHarness(t)
	createAll(t, h)
	h.server.d.Policy = fixedDenial{}
	p := expect(t, h.write("PATCH", "/api/v1/workers/review", `{"spec":{"description":"x"}}`, "", asAlice), 403, codeForbidden)
	v := *p.Violations
	var got []string
	for _, x := range v {
		got = append(got, string(x.Reason)+":"+x.Resource.Name)
	}
	if strings.Join(got, ",") != "adminConnect:api,adminConnect:fable,adminEdit:review,adminRelate:review" || p.TraceId == "" ||
		v[3].Association == nil || v[3].Association.Target.Name != "alpha" || v[3].Association.Container.Name != "review" {
		t.Errorf("violations %s", mustJSON(t, v))
	}
}

// TestForbiddenAllViolationsEngine is IT-PM-03 against the real
// PolicyEngine (C3): a user who drops a locked Model and sets a flag gets
// both violations.
func TestForbiddenAllViolationsEngine(t *testing.T) {
	h := newHarness(t, realPolicy)
	createAll(t, h)
	expect(t, h.write("PATCH", "/api/v1/workers/review", `{"spec":{"modelRefs":[{"name":"alpha","adminRelate":true}]}}`, "", asBob), 200, "")
	p := expect(t, h.write("PATCH", "/api/v1/workers/review", `{"flags":{"adminEdit":true},"spec":{"modelRefs":[]}}`, "", asAlice), 403, codeForbidden)
	var got []string
	for _, x := range *p.Violations {
		got = append(got, string(x.Reason)+":"+x.Resource.Name)
	}
	if strings.Join(got, ",") != "adminRelate:review,flagsAdminOnly:review" || p.TraceId == "" {
		t.Errorf("violations %s", mustJSON(t, *p.Violations))
	}
}

// realPolicy runs a harness on the real PolicyEngine with the shipped
// defaults.
func realPolicy(d *Deps) {
	pe, err := authz.NewPolicyEngine(shippedDefaults())
	if err != nil {
		panic(err)
	}
	d.Policy = pe
}

// TestValidationBeforeAuthorization is IT-PM-08: an invalid request is 422
// whatever the PolicyEngine would say.
func TestValidationBeforeAuthorization(t *testing.T) {
	h := newHarness(t)
	createAll(t, h)
	h.server.d.Policy = fixedDenial{}
	expect(t, h.write("PATCH", "/api/v1/workers/review", `{"spec":{"modelRefs":[{"name":"nope"}]}}`, "", asAlice), 422, codeValidation)
	expect(t, h.write("PATCH", "/api/v1/workers/review", `{"spec":{"description":"ok"}}`, "", asAlice), 403, codeForbidden)
}

func TestSetFlags(t *testing.T) {
	h := newHarness(t)
	createAll(t, h)
	for _, c := range []struct {
		path, workers string
	}{
		{"/api/v1/models/alpha/flags", "review"},
		{"/api/v1/credentials/anthropic-key/flags", "review"},
		{"/api/v1/endpoints/ep-bearer/flags", "review"},
		{"/api/v1/workers/review/flags", ""},
	} {
		r := h.write("PUT", c.path, `{"adminEdit":true,"adminConnect":true}`, "", asBob)
		expect(t, r, 200, "")
		var res struct {
			Flags           Flags `json:"flags"`
			Spec            map[string]any
			AffectedWorkers []string `json:"affectedWorkers"`
		}
		r.decode(t, &res)
		if !res.Flags.AdminEdit || !res.Flags.AdminConnect || strings.Join(res.AffectedWorkers, ",") != c.workers ||
			r.Header.Get("X-ADC-Commit") != h.headCommit() {
			t.Errorf("%s: %s", c.path, r.body)
		}
	}
	// PATCH may change flags or spec.permissions alone.
	for _, body := range []string{`{"flags":{"adminEdit":false,"adminConnect":false}}`, `{"spec":{"permissions":{"adminEdit":true,"adminConnect":false}}}`} {
		r := h.write("PATCH", "/api/v1/prompts/base", body, "", asBob)
		expect(t, r, 200, "")
		var res genericResource
		r.decode(t, &res)
		if want := strings.Contains(body, `"adminEdit":true`); res.Flags.AdminEdit != want {
			t.Errorf("PATCH %s: flags %+v", body, res.Flags)
		}
	}
	expect(t, h.write("PUT", "/api/v1/models/alpha/flags", `{"adminEdit":true}`, "", asBob), 422, codeValidation)
	expect(t, h.write("PUT", "/api/v1/models/alpha/flags", `{"adminEdit":true,"adminConnect":true,"adminRelate":true}`, "", asBob), 422, codeValidation)
	expect(t, h.write("PUT", "/api/v1/models/nope/flags", `{"adminEdit":true,"adminConnect":true}`, "", asBob), 404, codeNotFound)
	h.server.d.Policy = fixedDenial{}
	expect(t, h.write("PUT", "/api/v1/models/alpha/flags", `{"adminEdit":false,"adminConnect":false}`, "", asAlice), 403, codeForbidden)
}

func TestFlagsSummary(t *testing.T) {
	if got := flagsSummary(core.Flags{}, core.Flags{AdminEdit: true}); got != "flags: adminEdit false -> true" {
		t.Error(got)
	}
	if got := flagsSummary(core.Flags{AdminEdit: true}, core.Flags{AdminConnect: true}); got != "flags: adminEdit true -> false, adminConnect false -> true" {
		t.Error(got)
	}
}

// TestMergeValidationFailed is IT-API-56: two creates of one name from the
// same base merge without a git conflict; the validation of the merged
// tree fails the second (D-Q-47).
func TestMergeValidationFailed(t *testing.T) {
	h := newHarness(t)
	base := h.headCommit()
	expect(t, h.write("POST", "/api/v1/prompts", `{"metadata":{"name":"dup"},"spec":{"text":"a"}}`, base, asBob), 201, "")
	p := expect(t, h.write("POST", "/api/v1/prompts", `{"metadata":{"name":"dup"},"spec":{"text":"b"}}`, base, asBob), 422, codeValidation)
	if !hasFieldCode(p, errs.CodeMergeValidationFailed, "") || !hasFieldCode(p, validate.CodeNameTaken, "") ||
		p.MergeConflict == nil || *p.MergeConflict.TargetCommit == "" {
		t.Errorf("%s", mustJSON(t, p))
	}
	if l := h.do("GET", "/api/v1/prompts", nil, asBob).list(t); names(l) != "dup" {
		t.Errorf("prompts %s", names(l))
	}
}

// adc-eye.1: a GitRepository reference carries filterTo through the API;
// it is part of the relation, so a user cannot change it on an entry an
// admin locked; an invalid path and filterTo on another list are 422.
func TestWorkerFilterTo(t *testing.T) {
	h := newHarness(t, realPolicy)
	createAll(t, h)
	expect(t, h.write("PATCH", "/api/v1/workers/review", `{"spec":{"gitRepositoryRefs":[{"name":"repo","filterTo":"services/billing","adminRelate":true}]}}`, "", asBob), 200, "")
	var w genericResource
	h.do("GET", "/api/v1/workers/review", nil, asAlice).decode(t, &w)
	if got := string(mustJSON(t, w.Spec["gitRepositoryRefs"])); got != `[{"adminRelate":true,"filterTo":"services/billing","name":"repo"}]` {
		t.Errorf("gitRepositoryRefs %s", got)
	}
	if s := h.stored(core.ObjectRef{Kind: core.KindWorker, Name: "review"}).Spec.(*v1alpha1.WorkerSpec); s.GitRepositoryRefs[0].FilterTo != "services/billing" {
		t.Errorf("stored %+v", s.GitRepositoryRefs)
	}
	expect(t, h.write("PATCH", "/api/v1/workers/review", `{"spec":{"gitRepositoryRefs":[{"name":"repo","filterTo":"docs","adminRelate":true}]}}`, "", asAlice), 403, codeForbidden)
	expect(t, h.write("PATCH", "/api/v1/workers/review", `{"spec":{"gitRepositoryRefs":[{"name":"repo","filterTo":"/docs/"}]}}`, "", asBob), 422, codeValidation)
	expect(t, h.write("PATCH", "/api/v1/workers/review", `{"spec":{"connectionRefs":[{"name":"github-api","filterTo":"docs"}]}}`, "", asBob), 422, codeValidation)
}

// TestCredentialSourceNotWritable (adc-eye.10, release 0.2 security check):
// a write cannot point a Credential at another store entry. spec.source in a
// create, replace or merge patch is ignored: a new Credential's remote key is
// secrets.remoteKeyPrefix + its own id in secrets.storeRef, and an update
// keeps the stored source; the other Credential's entry is untouched.
func TestCredentialSourceNotWritable(t *testing.T) {
	h := newHarness(t)
	createAll(t, h)
	other := h.stored(core.ObjectRef{Kind: core.KindCredential, Name: "anthropic-key"})
	otherKey := other.Spec.(*v1alpha1.CredentialSpec).Source.RemoteRef.Key
	source := `"source":{"remoteRef":{"storeRef":{"kind":"ClusterSecretStore","name":"elsewhere"},"key":"` + otherKey + `"}}`

	for _, who := range []map[string]string{asBob, asAlice} {
		name := "stolen-" + who["X-Test-Subject"]
		expect(t, h.write("POST", "/api/v1/credentials",
			`{"metadata":{"name":"`+name+`"},"spec":{"type":"api-key",`+source+`},"value":{"data":"mine"}}`, "", who), 201, "")
		rec := h.stored(core.ObjectRef{Kind: core.KindCredential, Name: name})
		want := v1alpha1.CredentialRemoteRef{StoreRef: v1alpha1.SecretStoreRef{Kind: "ClusterSecretStore", Name: "vault"}, Key: "adc/credentials/" + rec.ID}
		if got := rec.Spec.(*v1alpha1.CredentialSpec).Source.RemoteRef; got != want {
			t.Errorf("%s: create stored source %+v, want %+v", name, got, want)
		}
		for _, w := range []struct{ method, body string }{
			{"PUT", `{"metadata":{"name":"` + name + `"},"spec":{"type":"api-key",` + source + `}}`},
			{"PATCH", `{"spec":{` + source + `}}`},
		} {
			expect(t, h.write(w.method, "/api/v1/credentials/"+name, w.body, "", who), 200, "")
			if got := h.stored(core.ObjectRef{Kind: core.KindCredential, Name: name}).Spec.(*v1alpha1.CredentialSpec).Source.RemoteRef; got != want {
				t.Errorf("%s: %s stored source %+v, want %+v", name, w.method, got, want)
			}
		}
		if v, err := h.value(name); err != nil || v != "mine" {
			t.Errorf("%s: value %q, %v", name, v, err)
		}
	}
	if v, err := h.value("anthropic-key"); err != nil || v != "sk-test-1" {
		t.Errorf("the other Credential's value: %q, %v", v, err)
	}
}
