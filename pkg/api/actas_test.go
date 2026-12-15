package api

import (
	"encoding/json"
	"testing"
)

// actAs returns the headers of who plus X-ADC-Act-As: value.
func actAs(who map[string]string, value string) map[string]string {
	h := map[string]string{"X-ADC-Act-As": value}
	for k, v := range who {
		h[k] = v
	}
	return h
}

// TestActAsUserMe: /me reports the real role and actingAsUser; the header is
// ignored for a user (docs/00 §29, FR-242).
func TestActAsUserMe(t *testing.T) {
	h := newHarness(t)
	for _, c := range []struct {
		name   string
		who    map[string]string
		role   MeRole
		acting bool
	}{
		{"admin", asBob, "admin", false},
		{"admin acting", actAs(asBob, "user"), "admin", true},
		{"admin, other value", actAs(asBob, "admin"), "admin", false},
		{"user", asAlice, "user", false},
		{"user sending the header", actAs(asAlice, "user"), "user", false},
	} {
		var me Me
		h.do("GET", "/api/v1/me", nil, c.who).decode(t, &me)
		if me.Role != c.role || me.ActingAsUser != c.acting {
			t.Errorf("%s: %+v", c.name, me)
		}
	}
}

// TestActAsUserDecisions: with the real PolicyEngine, an admin acting as
// user gets the user's allowedActions and the user's 403; without the header
// the same request is the admin's. The whole permission matrix is in
// pkg/authz TestPermissionMatrix.
func TestActAsUserDecisions(t *testing.T) {
	h := newHarness(t, realPolicy)
	createAll(t, h)
	allowed := func(who map[string]string) map[string]any {
		var res genericResource
		h.do("GET", "/api/v1/models/alpha", nil, who).decode(t, &res)
		var aa map[string]any
		if err := json.Unmarshal(res.AllowedActions, &aa); err != nil {
			t.Fatal(err)
		}
		return aa
	}
	admin, acting, user := allowed(asBob), allowed(actAs(asBob, "user")), allowed(asAlice)
	if admin["changeFlags"] != true || acting["changeFlags"] != false {
		t.Errorf("admin: %v", admin)
	}
	if string(mustJSON(t, acting)) != string(mustJSON(t, user)) {
		t.Errorf("acting admin %v, user %v", acting, user)
	}
	body := `{"adminEdit":true,"adminConnect":true}`
	expect(t, h.write("PUT", "/api/v1/models/alpha/flags", body, "", actAs(asBob, "user")), 403, codeForbidden)
	expect(t, h.write("PUT", "/api/v1/models/alpha/flags", body, "", asAlice), 403, codeForbidden)
	expect(t, h.write("PUT", "/api/v1/models/alpha/flags", body, "", asBob), 200, "")
}
