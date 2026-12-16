package api

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
	"github.com/lago-morph/agent-dev-console/pkg/runtime/generator"
)

// A credential per Connection origin at the API (docs/00 §31, FR-094 as
// revised; decision log adc-2l2.1 items 1, 4, 11; bead adc-2l2.7).

// connBody is a Connection write body with the given origins (JSON array)
// and flags (JSON object, "" = none).
func connBody(name, flags, origins string) string {
	f := ""
	if flags != "" {
		f = `"flags":` + flags + `,`
	}
	return `{"metadata":{"name":"` + name + `"},` + f + `"spec":{"egress":{"origins":` + origins + `}}}`
}

const (
	// Two origins with a credential each (by name and as a Secret), one without.
	originsTwoCreds = `[` +
		`{"name":"api","origin":"https://api.github.com","rules":[{"path":"/repos","methods":["GET"]}],"credential":{"credentialRef":{"name":"ep-token"}}},` +
		`{"name":"public","origin":"https://raw.githubusercontent.com"},` +
		`{"name":"es","origin":"https://search.example.com","credential":{"secretRef":{"name":"es","key":"v"},"in":"query","name":"api_key","format":"{{value}}"}}]`
	// One origin whose credential is Admin-relate locked.
	originsLocked = `[{"name":"api","origin":"https://api.github.com","rules":[{"path":"/repos","methods":["GET"]}],` +
		`"credential":{"credentialRef":{"name":"ep-token"},"adminRelate":true}}]`
	openFlags = `{"adminEdit":false,"adminConnect":false}`
)

// connSpec reads a Connection and returns its spec as JSON.
func connSpec(t *testing.T, h *harness, name string, who map[string]string) map[string]any {
	t.Helper()
	r := h.do("GET", "/api/v1/connections/"+name, nil, who)
	if r.StatusCode != 200 {
		t.Fatalf("read %s: %d %s", name, r.StatusCode, r.body)
	}
	var res struct {
		Spec map[string]any `json:"spec"`
	}
	r.decode(t, &res)
	return res.Spec
}

// TestConnectionOriginCredentialRoundTrip: a create with a credential per
// origin stores the Credential's id and the filled defaults, and reads back
// by name with no Credential id and no value; the Credential lists the Connection once
// as referrer.
func TestConnectionOriginCredentialRoundTrip(t *testing.T) {
	h := newHarness(t)
	createAll(t, h)
	expect(t, h.write("POST", "/api/v1/connections", connBody("multi", "", originsTwoCreds), "", asBob), 201, "")

	stored := h.stored(core.ObjectRef{Kind: core.KindConnection, Name: "multi"}).Spec.(*v1alpha1.ConnectionSpec)
	o := stored.Egress.Origins
	if len(o) != 3 || o[1].Credential != nil {
		t.Fatalf("stored %+v", stored)
	}
	if c := o[0].Credential; c == nil || c.CredentialRef == nil || c.CredentialRef.ID != idOf(t, h, core.KindCredential, "ep-token") ||
		c.In != "header" || c.Name != "Authorization" || c.Format != "Bearer {{value}}" {
		t.Errorf("origin api credential %+v", o[0].Credential)
	}
	if c := o[2].Credential; c == nil || c.SecretRef == nil || *c.SecretRef != (v1alpha1.SecretKeyRef{Name: "es", Key: "v"}) ||
		c.In != "query" || c.Name != "api_key" || c.Format != "{{value}}" {
		t.Errorf("origin es credential %+v", o[2].Credential)
	}

	r := h.do("GET", "/api/v1/connections/multi", nil, asAlice)
	if strings.Contains(string(r.body), "tok-1") || strings.Contains(string(r.body), idOf(t, h, core.KindCredential, "ep-token")) {
		t.Errorf("read shows a value or an id: %s", r.body)
	}
	spec := connSpec(t, h, "multi", asAlice)
	got := mustJSON(t, spec["egress"].(map[string]any)["origins"])
	want := `[{"credential":{"credentialRef":{"name":"ep-token"},"format":"Bearer {{value}}","in":"header","name":"Authorization"},"name":"api","origin":"https://api.github.com","rules":[{"id":` +
		`"` + stored.Egress.Origins[0].Rules[0].ID + `","methods":["GET"],"path":"/repos"}]},` +
		`{"name":"public","origin":"https://raw.githubusercontent.com"},` +
		`{"credential":{"format":"{{value}}","in":"query","name":"api_key","secretRef":{"key":"v","name":"es"}},"name":"es","origin":"https://search.example.com"}]`
	if string(got) != want {
		t.Errorf("origins\n%s\nwant\n%s", got, want)
	}
	if _, ok := spec["credential"]; ok {
		t.Errorf("spec.credential returned: %v", spec)
	}

	r = h.do("GET", "/api/v1/credentials/ep-token/referrers", nil, asAlice)
	if !strings.Contains(string(r.body), `"name":"multi"`) || strings.Count(string(r.body), `"name":"multi"`) != 1 {
		t.Errorf("referrers %s", r.body)
	}

	// Renaming the Credential keeps the reference (by id): the read shows the new name.
	expect(t, h.write("PATCH", "/api/v1/credentials/ep-token", `{"metadata":{"name":"gh-token"}}`, "", asBob), 200, "")
	spec = connSpec(t, h, "multi", asAlice)
	c := spec["egress"].(map[string]any)["origins"].([]any)[0].(map[string]any)["credential"].(map[string]any)
	if got := mustJSON(t, c["credentialRef"]); string(got) != `{"name":"gh-token"}` {
		t.Errorf("after rename: %s", got)
	}
}

// idOf is the id of a stored object.
func idOf(t *testing.T, h *harness, kind core.Kind, name string) string {
	t.Helper()
	return h.stored(core.ObjectRef{Kind: kind, Name: name}).ID
}

// TestConnectionOriginCredentialValidation: the field errors of an origin
// credential name its path; an inline Credential in the origin slot is
// refused like elsewhere (AC-CRED-22); the removed Connection-level
// spec.credential is refused (decision log adc-2l2.1 item 6).
func TestConnectionOriginCredentialValidation(t *testing.T) {
	h := newHarness(t)
	createAll(t, h)
	origin := func(cred string) string {
		return `[{"name":"api","origin":"https://api.github.com","credential":` + cred + `}]`
	}
	runSaves(t, h, []saveCase{
		{"unknown credential", "POST", "/api/v1/connections", connBody("c1", "", origin(`{"credentialRef":{"name":"nope"}}`)), 422,
			generator.CodeReferenceNotFound, "spec.egress.origins[0].credential.credentialRef"},
		{"both refs", "POST", "/api/v1/connections", connBody("c2", "", origin(`{"credentialRef":{"name":"ep-token"},"secretRef":{"name":"k","key":"v"}}`)), 422,
			errs.CodeCredentialSlotInvalid, "spec.egress.origins[0].credential.secretRef"},
		{"bad format", "POST", "/api/v1/connections", connBody("c3", "", origin(`{"credentialRef":{"name":"ep-token"},"format":"Bearer"}`)), 422,
			errs.CodeInvalidSpec, "spec.egress.origins[0].credential.format"},
		{"inline value", "POST", "/api/v1/connections", connBody("c4", "", origin(`{"credentialRef":{"name":"ep-token"},"value":"secret-1"}`)), 422, errs.CodeInvalidSpec, ""},
		{"inline credential object", "POST", "/api/v1/connections", connBody("c5", "", origin(`{"credential":{"metadata":{"name":"x"},"spec":{"type":"api-key"},"value":{"data":"secret-1"}}}`)), 422, errs.CodeInvalidSpec, ""},
		{"inline generate", "POST", "/api/v1/connections", connBody("c6", "", origin(`{"generate":true}`)), 422, errs.CodeInvalidSpec, ""},
		{"legacy spec.credential", "POST", "/api/v1/connections",
			`{"metadata":{"name":"c8"},"spec":{"credential":{"credentialRef":{"name":"ep-token"}},"egress":{"origins":[{"name":"api","origin":"https://api.github.com"}]}}}`, 422,
			errs.CodeInvalidSpec, ""},
		{"no credential", "POST", "/api/v1/connections", connBody("c9", "", `[{"name":"api","origin":"https://api.github.com"}]`), 201, "", ""},
	})
	// No Credential was created by the inline attempts.
	var list struct {
		Items []json.RawMessage `json:"items"`
	}
	h.do("GET", "/api/v1/credentials", nil, asBob).decode(t, &list)
	if len(list.Items) != 2 {
		t.Errorf("%d Credentials, want 2", len(list.Items))
	}
}

// violations returns "reason:role" of every violation of a 403.
func violations(t *testing.T, p Problem) string {
	t.Helper()
	var got []string
	for _, v := range *p.Violations {
		role := ""
		if v.Association != nil {
			role = v.Association.Role
		}
		got = append(got, string(v.Reason)+":"+role)
	}
	return strings.Join(got, ",")
}

// TestConnectionOriginCredentialAdminRelate: on the real PolicyEngine a user
// cannot change a locked origin credential or remove its origin (403
// adminRelate naming credential.connection[<origin>]); renaming the origin
// and editing its URL and rules is allowed; an admin may change it.
func TestConnectionOriginCredentialAdminRelate(t *testing.T) {
	h := newHarness(t, realPolicy)
	createAll(t, h)
	expect(t, h.write("POST", "/api/v1/connections", connBody("locked", openFlags, originsLocked), "", asBob), 201, "")
	extra := `{"name":"other","origin":"https://other.example.com"}`

	for _, c := range []struct{ name, origins string }{
		{"change in/name/format", `[{"name":"api","origin":"https://api.github.com","rules":[{"path":"/repos","methods":["GET"]}],` +
			`"credential":{"credentialRef":{"name":"ep-token"},"name":"X-Token","format":"{{value}}","adminRelate":true}}]`},
		{"switch to a Secret", `[{"name":"api","origin":"https://api.github.com","credential":{"secretRef":{"name":"k","key":"v"},"adminRelate":true}}]`},
		{"remove the credential", `[{"name":"api","origin":"https://api.github.com"}]`},
		{"remove the origin", `[` + extra + `]`},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := expect(t, h.write("PUT", "/api/v1/connections/locked", connBody("locked", openFlags, c.origins), "", asAlice), 403, codeForbidden)
			if got := violations(t, p); !strings.HasPrefix(got, "adminRelate:credential.connection[api]") {
				t.Errorf("violations %s", got)
			}
		})
	}

	// Renaming the origin and editing its URL and rules, and adding an origin, is allowed.
	moved := `[{"name":"github","origin":"https://github.example.com","rules":[{"path":"/orgs","methods":["GET","POST"]}],` +
		`"credential":{"credentialRef":{"name":"ep-token"},"adminRelate":true}},` + extra + `]`
	expect(t, h.write("PUT", "/api/v1/connections/locked", connBody("locked", openFlags, moved), "", asAlice), 200, "")
	o := h.stored(core.ObjectRef{Kind: core.KindConnection, Name: "locked"}).Spec.(*v1alpha1.ConnectionSpec).Egress.Origins
	if o[0].Name != "github" || o[0].Credential == nil || o[0].Credential.AdminRelate == nil || !*o[0].Credential.AdminRelate {
		t.Errorf("stored origins %+v", o)
	}

	// The read names the locked relationship by its origin (for the UI's origin cards).
	var res struct {
		AllowedActions AllowedActions `json:"allowedActions"`
	}
	h.do("GET", "/api/v1/connections/locked", nil, asAlice).decode(t, &res)
	if pa := res.AllowedActions.ProtectedAssociations; len(pa) != 1 || pa[0].Role != "credential.connection[github]" || pa[0].Target == nil || pa[0].Target.Name != "ep-token" {
		t.Errorf("protectedAssociations %s", mustJSON(t, pa))
	}

	// A user cannot unlock it; an admin can change it.
	unlocked := strings.Replace(moved, `,"adminRelate":true`, ``, 1)
	expect(t, h.write("PUT", "/api/v1/connections/locked", connBody("locked", openFlags, unlocked), "", asAlice), 403, codeForbidden)
	expect(t, h.write("PUT", "/api/v1/connections/locked", connBody("locked", openFlags, `[`+extra+`]`), "", asBob), 200, "")
}

// TestConnectionOriginCredentialAdminConnect: a user who picks an
// adminConnect Credential on a new origin gets 403 adminConnect; with an
// unrestricted Credential the same change is allowed. An attached adminConnect
// Credential stays attached when its origin is renamed or moved, but a user
// cannot add it to a second origin.
func TestConnectionOriginCredentialAdminConnect(t *testing.T) {
	h := newHarness(t, realPolicy)
	createAll(t, h)
	expect(t, h.write("POST", "/api/v1/credentials", `{"metadata":{"name":"free-token"},"flags":{"adminEdit":false,"adminConnect":false},"spec":{"type":"bearer-token"},"value":{"data":"tok-2"}}`, "", asBob), 201, "")
	expect(t, h.write("PUT", "/api/v1/credentials/ep-token/flags", `{"adminEdit":true,"adminConnect":true}`, "", asBob), 200, "")
	expect(t, h.write("POST", "/api/v1/connections", connBody("open", openFlags, `[{"name":"api","origin":"https://api.github.com"}]`), "", asBob), 201, "")

	withCred := func(cred string) string {
		return `[{"name":"api","origin":"https://api.github.com"},{"name":"up","origin":"https://uploads.github.com","credential":{"credentialRef":{"name":"` + cred + `"}}}]`
	}
	p := expect(t, h.write("PUT", "/api/v1/connections/open", connBody("open", openFlags, withCred("ep-token")), "", asAlice), 403, codeForbidden)
	if got := violations(t, p); got != "adminConnect:credential.connection[up]" || (*p.Violations)[0].Resource.Name != "ep-token" {
		t.Errorf("violations %s", mustJSON(t, *p.Violations))
	}
	expect(t, h.write("PUT", "/api/v1/connections/open", connBody("open", openFlags, withCred("free-token")), "", asAlice), 200, "")

	// Once an admin has attached the adminConnect Credential, a user may still
	// rename its origin and change where it is sent (docs/00 §20.1), but may
	// not attach it to a second origin: that is a new relationship.
	expect(t, h.write("PUT", "/api/v1/connections/open", connBody("open", openFlags, withCred("ep-token")), "", asBob), 200, "")
	renamed := `[{"name":"api","origin":"https://api.github.com"},{"name":"uploads","origin":"https://up.example.com","credential":{"credentialRef":{"name":"ep-token"}}}]`
	expect(t, h.write("PUT", "/api/v1/connections/open", connBody("open", openFlags, renamed), "", asAlice), 200, "")
	twice := `[{"name":"api","origin":"https://api.github.com","credential":{"credentialRef":{"name":"ep-token"}}},{"name":"uploads","origin":"https://up.example.com","credential":{"credentialRef":{"name":"ep-token"}}}]`
	p = expect(t, h.write("PUT", "/api/v1/connections/open", connBody("open", openFlags, twice), "", asAlice), 403, codeForbidden)
	if got := violations(t, p); !strings.HasPrefix(got, "adminConnect:credential.connection[") {
		t.Errorf("second origin: violations %s", got)
	}
}

// TestConnectionOriginCredentialDeleteInUse: a Credential used by an origin
// cannot be deleted (409 inUse naming the Connection once, also when two
// origins use it).
func TestConnectionOriginCredentialDeleteInUse(t *testing.T) {
	h := newHarness(t, func(d *Deps) { d.Policy = adminEditPolicy{} })
	createAll(t, h)
	expect(t, h.write("POST", "/api/v1/credentials", `{"metadata":{"name":"conn-token"},"spec":{"type":"bearer-token"},"value":{"data":"tok-3"}}`, "", asBob), 201, "")
	twice := `[{"name":"a","origin":"https://a.example.com","credential":{"credentialRef":{"name":"conn-token"}}},` +
		`{"name":"b","origin":"https://b.example.com","credential":{"credentialRef":{"name":"conn-token"},"in":"query","name":"k","format":"{{value}}"}}]`
	expect(t, h.write("POST", "/api/v1/connections", connBody("two", "", twice), "", asBob), 201, "")
	p := expect(t, h.write("DELETE", "/api/v1/credentials/conn-token", nil, "", asBob), 409, codeInUse)
	if got := mustJSON(t, p.Referrers); string(got) != `[{"kind":"Connection","name":"two"}]` {
		t.Errorf("referrers %s", got)
	}
	// Once no origin uses it, it can be deleted.
	expect(t, h.write("PUT", "/api/v1/connections/two", connBody("two", "", `[{"name":"a","origin":"https://a.example.com"}]`), "", asBob), 200, "")
	expect(t, h.write("DELETE", "/api/v1/credentials/conn-token", nil, "", asBob), 200, "")
}
