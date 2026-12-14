package api

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/lago-morph/agent-dev-console/pkg/authz"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/storage"
)

// adminEditPolicy is a test PolicyEngine with only the adminEdit rule:
// a user may not change or delete an object with adminEdit set; relations
// with Admin relate are protected for users. It is no substitute for the
// real engine (C3) and tests only how the API reports decisions.
type adminEditPolicy struct{}

func (adminEditPolicy) deny(p core.Principal, o core.Object) []authz.DenialReason {
	if p.Role == core.RoleAdmin || o == nil || !o.Flags().AdminEdit {
		return nil
	}
	return []authz.DenialReason{{Code: authz.ReasonAdminEdit, Resource: o.Ref()}}
}

func (e adminEditPolicy) AuthorizeChange(p core.Principal, before, after core.Object, _ authz.TargetFlags) authz.Decision {
	r := e.deny(p, before)
	return authz.Decision{Allowed: len(r) == 0, Reasons: r}
}

func (adminEditPolicy) AuthorizeAction(p core.Principal, _ authz.Action, o core.Object) authz.Decision {
	return authz.Decision{Allowed: p.Role == core.RoleAdmin || !o.Flags().AdminEdit}
}

func (e adminEditPolicy) AllowedActions(p core.Principal, o core.Object, _ authz.TargetFlags) authz.AllowedActions {
	ok := len(e.deny(p, o)) == 0
	a := authz.AllowedActions{Update: ok, Delete: ok, ChangeContainedLists: ok, DisplayValue: ok, WriteValue: ok,
		ChangeFlags: p.Role == core.RoleAdmin, EditRelateFlags: p.Role == core.RoleAdmin}
	if p.Role != core.RoleAdmin {
		for _, as := range o.Associations() {
			if as.AdminRelate {
				a.ProtectedAssociations = append(a.ProtectedAssociations, as)
			}
		}
	}
	return a
}

// genericResource is a resource with its spec as a JSON object.
type genericResource struct {
	Kind           string          `json:"kind"`
	Metadata       Metadata        `json:"metadata"`
	Flags          Flags           `json:"flags"`
	Spec           map[string]any  `json:"spec"`
	Modes          []string        `json:"modes"`
	Enabled        *bool           `json:"enabled"`
	AllowedActions json.RawMessage `json:"allowedActions"`
	UsedBy         *UsedBy         `json:"usedBy"`
}

type genericList struct {
	Items  []genericResource `json:"items"`
	Commit string            `json:"commit"`
}

func (r response) list(t *testing.T) genericList {
	t.Helper()
	if r.StatusCode != 200 {
		t.Fatalf("status %d: %s", r.StatusCode, r.body)
	}
	var l genericList
	r.decode(t, &l)
	return l
}

func names(l genericList) string {
	var n []string
	for _, it := range l.Items {
		n = append(n, it.Metadata.Name)
	}
	return strings.Join(n, ",")
}

func TestListGetEveryKind(t *testing.T) {
	h := newHarness(t)
	commit := string(h.seed(baseline()...))
	want := map[string]string{
		"workers": "review", "models": "alpha", "connections": "github-api", "gitrepositories": "repo",
		"prompts": "base", "credentials": "anthropic-key,ep-token", "endpoints": "ep-bearer,ep-off",
	}
	for _, kind := range storage.Kinds {
		plural := storage.KindPlural(kind)
		r := h.do("GET", "/api/v1/"+plural, nil, asAlice)
		l := r.list(t)
		if got := names(l); got != want[plural] {
			t.Errorf("%s: %q, want %q", plural, got, want[plural])
		}
		if l.Commit != commit || r.Header.Get("X-ADC-Commit") != commit {
			t.Errorf("%s: commit %q / header %q, want %q", plural, l.Commit, r.Header.Get("X-ADC-Commit"), commit)
		}
		for _, it := range l.Items {
			if strings.Contains(string(mustJSON(t, it.Spec)), "11111111-") {
				t.Errorf("%s %s: spec shows an id: %v", plural, it.Metadata.Name, it.Spec)
			}
			p := it.Spec["permissions"].(map[string]any)
			if p["adminEdit"] != it.Flags.AdminEdit || p["adminConnect"] != it.Flags.AdminConnect {
				t.Errorf("%s %s: flags %+v vs spec.permissions %v", plural, it.Metadata.Name, it.Flags, p)
			}
			if it.Kind != string(kind) || it.Metadata.SchemaVersion != "v1alpha1" || it.Metadata.Commit != commit ||
				it.Metadata.CreatedBy == nil || *it.Metadata.CreatedBy != "bob" || it.Metadata.UpdatedAt == nil {
				t.Errorf("%s %s: %+v", plural, it.Metadata.Name, it.Metadata)
			}
			g := h.do("GET", "/api/v1/"+plural+"/"+it.Metadata.Name, nil, asAlice)
			var one genericResource
			g.decode(t, &one)
			if g.StatusCode != 200 || g.Header.Get("X-ADC-Commit") != commit || string(mustJSON(t, one.Spec)) != string(mustJSON(t, it.Spec)) {
				t.Errorf("GET %s/%s: %d %s", plural, it.Metadata.Name, g.StatusCode, g.body)
			}
		}
		if r := h.do("GET", "/api/v1/"+plural+"/nope", nil, asAlice); r.StatusCode != 404 || r.problem(t).Code != codeNotFound {
			t.Errorf("GET %s/nope: %d", plural, r.StatusCode)
		}
	}

	var w genericResource
	h.do("GET", "/api/v1/workers/review", nil, asAlice).decode(t, &w)
	got := string(mustJSON(t, w.Spec))
	for _, s := range []string{
		`"systemPrompt":[{"promptRef":{"name":"base"}},{"adminRelate":true,"text":"Answer briefly."}]`,
		`"modelRefs":[{"adminRelate":true,"name":"alpha"}]`,
		`"connectionRefs":[{"name":"github-api"}]`,
		`"gitRepositoryRefs":[{"name":"repo"}]`,
		`"endpointRefs":[{"name":"ep-bearer"}]`,
	} {
		if !strings.Contains(got, s) {
			t.Errorf("worker spec %s lacks %s", got, s)
		}
	}
	if w.Metadata.Description == nil || *w.Metadata.Description != "Reviews pull requests" {
		t.Errorf("metadata.description %v", w.Metadata.Description)
	}
	var c genericResource
	h.do("GET", "/api/v1/credentials/anthropic-key", nil, asAlice).decode(t, &c)
	if _, ok := c.Spec["source"]; ok || c.Spec["valueVersion"] != float64(1) || c.Spec["type"] != "api-key" {
		t.Errorf("credential spec %v", c.Spec)
	}
	var m genericResource
	h.do("GET", "/api/v1/models/alpha", nil, asAlice).decode(t, &m)
	if cr, _ := m.Spec["credentialRef"].(map[string]any); cr["name"] != "anthropic-key" || m.Spec["credentialAdminRelate"] != true {
		t.Errorf("model spec %v", m.Spec)
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestListFilterSort(t *testing.T) {
	h := newHarness(t)
	h.seed(baseline()...)
	for _, c := range []struct{ path, want string }{
		{"/api/v1/workers?q=PULL", "review"},
		{"/api/v1/workers?q=rev", "review"},
		{"/api/v1/workers?q=zzz", ""},
		{"/api/v1/credentials?q=anthropic", "anthropic-key"},
		{"/api/v1/credentials?q=api%20key", "anthropic-key"},
		{"/api/v1/models?usedBy=Worker/review", "alpha"},
		{"/api/v1/endpoints?usedBy=workers/review", "ep-bearer"},
		{"/api/v1/credentials?usedBy=Model/alpha", "anthropic-key"},
		{"/api/v1/credentials?usedBy=Endpoint/ep-bearer", "ep-token"},
		{"/api/v1/prompts?usedBy=Worker/nobody", ""},
		{"/api/v1/endpoints?sort=name", "ep-bearer,ep-off"},
		{"/api/v1/endpoints?sort=updatedAt", "ep-bearer,ep-off"},
	} {
		if got := names(h.do("GET", c.path, nil, asAlice).list(t)); got != c.want {
			t.Errorf("%s: %q, want %q", c.path, got, c.want)
		}
	}
	for _, bad := range []string{"usedBy=review", "usedBy=Thing/x", "usedBy=Worker/"} {
		if r := h.do("GET", "/api/v1/models?"+bad, nil, asAlice); r.StatusCode != 422 || r.problem(t).Code != codeValidation {
			t.Errorf("%s: %d", bad, r.StatusCode)
		}
	}
}

// TestEndpointList is the list and read part of IT-API-33: type, served
// modes, sides, enabled flag and subscriber count, no status, no secret.
func TestEndpointList(t *testing.T) {
	h := newHarness(t)
	h.seed(baseline()...)
	l := h.do("GET", "/api/v1/endpoints", nil, asAlice).list(t)
	if len(l.Items) != 2 {
		t.Fatalf("items %v", l.Items)
	}
	b, off := l.Items[0], l.Items[1]
	if b.Spec["type"] != "bearer-token" || strings.Join(b.Modes, ",") != "async,sync,sync-streaming" || b.Enabled == nil || !*b.Enabled ||
		b.Spec["internal"] != true || b.Spec["external"] != true || b.UsedBy == nil || b.UsedBy.Count != 1 || *b.UsedBy.RuntimeAgents != 1 {
		t.Errorf("ep-bearer %+v", b)
	}
	if off.Spec["type"] != "webhook" || strings.Join(off.Modes, ",") != "async" || off.Enabled == nil || *off.Enabled ||
		off.UsedBy.Count != 0 || *off.UsedBy.RuntimeAgents != 0 {
		t.Errorf("ep-off %+v", off)
	}
	if _, ok := b.Spec["status"]; ok {
		t.Error("status field")
	}
	var m genericResource
	h.do("GET", "/api/v1/models/alpha", nil, asAlice).decode(t, &m)
	if m.UsedBy.Count != 1 || *m.UsedBy.RuntimeAgents != 1 || m.Modes != nil || m.Enabled != nil {
		t.Errorf("model alpha %+v", m)
	}
}

func TestReferrers(t *testing.T) {
	h := newHarness(t)
	commit := string(h.seed(baseline()...))
	for path, want := range map[string]string{
		"/api/v1/models/alpha/referrers":              "Worker/review",
		"/api/v1/credentials/anthropic-key/referrers": "Model/alpha",
		"/api/v1/credentials/ep-token/referrers":      "Endpoint/ep-bearer",
		"/api/v1/endpoints/ep-bearer/referrers":       "Worker/review",
		"/api/v1/prompts/base/referrers":              "Worker/review",
		"/api/v1/endpoints/ep-off/referrers":          "",
		"/api/v1/workers/review/referrers":            "",
	} {
		r := h.do("GET", path, nil, asAlice)
		var refs Referrers
		r.decode(t, &refs)
		var got []string
		for _, x := range refs.Referrers {
			got = append(got, string(x.Kind)+"/"+x.Name)
		}
		if r.StatusCode != 200 || strings.Join(got, ",") != want || r.Header.Get("X-ADC-Commit") != commit {
			t.Errorf("%s: %d %q, want %q", path, r.StatusCode, got, want)
		}
	}
	if r := h.do("GET", "/api/v1/models/nope/referrers", nil, asAlice); r.StatusCode != 404 {
		t.Errorf("unknown: %d", r.StatusCode)
	}
}

// TestAllowedActionsNoInvoke is IT-PM-04 (allowedActions has no invoke)
// plus how the API reports the PolicyEngine's affordances.
func TestAllowedActionsNoInvoke(t *testing.T) {
	h := newHarness(t, func(d *Deps) { d.Policy = adminEditPolicy{} })
	h.seed(baseline()...)
	for _, kind := range storage.Kinds {
		for _, it := range h.do("GET", "/api/v1/"+storage.KindPlural(kind), nil, asAlice).list(t).Items {
			var a map[string]any
			if err := json.Unmarshal(it.AllowedActions, &a); err != nil {
				t.Fatal(err)
			}
			if _, ok := a["invoke"]; ok {
				t.Errorf("%s %s: allowedActions has invoke", kind, it.Metadata.Name)
			}
			_, dv := a["displayValue"]
			_, wv := a["writeValue"]
			if (kind == core.KindCredential) != dv || dv != wv {
				t.Errorf("%s: displayValue/writeValue present = %v/%v", kind, dv, wv)
			}
		}
	}
	var model struct {
		AllowedActions AllowedActions `json:"allowedActions"`
	}
	h.do("GET", "/api/v1/models/alpha", nil, asAlice).decode(t, &model)
	a := model.AllowedActions
	if a.Update || a.Delete || a.ChangeFlags || len(a.DenialHints) != 1 || a.DenialHints[0].Reason != "adminEdit" ||
		a.DenialHints[0].Resource.Name != "alpha" || len(a.ProtectedAssociations) != 1 ||
		a.ProtectedAssociations[0].Role != "credential.inference" || a.ProtectedAssociations[0].Target.Name != "anthropic-key" {
		t.Errorf("alice on Model alpha: %+v", a)
	}
	h.do("GET", "/api/v1/models/alpha", nil, asBob).decode(t, &model)
	if a := model.AllowedActions; !a.Update || !a.Delete || !a.ChangeFlags || !a.EditRelateFlags || len(a.DenialHints) != 0 || len(a.ProtectedAssociations) != 0 {
		t.Errorf("bob on Model alpha: %+v", a)
	}
	var worker struct {
		AllowedActions AllowedActions `json:"allowedActions"`
	}
	h.do("GET", "/api/v1/workers/review", nil, asAlice).decode(t, &worker)
	var roles []string
	for _, p := range worker.AllowedActions.ProtectedAssociations {
		roles = append(roles, p.Role)
		if p.Role == "promptChain[1]" && p.Target != nil {
			t.Errorf("inline chain item has a target: %+v", p)
		}
	}
	if !worker.AllowedActions.Update || strings.Join(roles, ",") != "promptChain[1],model" {
		t.Errorf("alice on Worker review: %+v", worker.AllowedActions)
	}
}
