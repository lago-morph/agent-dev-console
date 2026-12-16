package graph_test

import (
	"testing"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/authz"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/storage"
	"github.com/lago-morph/agent-dev-console/pkg/storage/graph"
)

// TestConnectionOriginCredentialLock checks that the per-origin AS-7
// associations give the Admin relate semantics of decision log adc-2l2.1
// item 4 with the PolicyEngine unchanged (docs/04 §4.2.2 step 4 matches by
// role class, target and attrs): the origin's URL and rules stay editable,
// renaming the origin or moving the identical locked block to another
// origin is allowed; removing the locked origin or its credential, changing
// the credential or in/name/format, or unlocking it is denied.
func TestConnectionOriginCredentialLock(t *testing.T) {
	d := authz.KindDefaults{}
	for _, k := range storage.Kinds {
		d[k] = authz.KindDefault{}
	}
	const idCred2 = "00000000-0000-4000-8000-0000000000aa"
	pe, err := authz.NewPolicyEngine(d)
	if err != nil {
		t.Fatal(err)
	}
	locked := func() *v1alpha1.CredentialBinding {
		return &v1alpha1.CredentialBinding{
			CredentialRef: lref(idCred), In: "header", Name: "Authorization", Format: "Bearer {{value}}",
			RelationLock: v1alpha1.RelationLock{AdminRelate: ptr(true)},
		}
	}
	base := func() *v1alpha1.ConnectionSpec {
		return &v1alpha1.ConnectionSpec{Egress: v1alpha1.EgressSpec{Origins: []v1alpha1.EgressOrigin{
			{Name: "api", Origin: "https://api.github.com", Credential: locked()},
			{Name: "uploads", Origin: "https://uploads.github.com"},
		}}}
	}
	view := func(s *v1alpha1.ConnectionSpec) core.Object {
		t.Helper()
		names := map[string]string{idCred: "token", idCred2: "other"}
		o, err := graph.View(rec(core.KindConnection, idConn, "github", s), func(_ core.Kind, id string) (string, bool) {
			n, ok := names[id]
			return n, ok
		})
		if err != nil {
			t.Fatal(err)
		}
		return o
	}
	user := core.Principal{Subject: "u", Role: core.RoleUser}
	flags := func(core.ObjectRef) (core.Flags, bool) { return core.Flags{}, true }
	for _, tc := range []struct {
		name  string
		mut   func(*v1alpha1.ConnectionSpec)
		allow bool
	}{
		{"origin url and rules editable", func(s *v1alpha1.ConnectionSpec) {
			s.Egress.Origins[0].Origin = "https://ghe.example.com"
			s.Egress.Origins[0].Rules = []v1alpha1.EgressRule{{ID: "r1", Path: "/repos", Methods: []v1alpha1.HTTPMethod{"GET"}}}
		}, true},
		{"rename origin", func(s *v1alpha1.ConnectionSpec) { s.Egress.Origins[0].Name = "rest" }, true},
		{"move locked block to another origin", func(s *v1alpha1.ConnectionSpec) {
			s.Egress.Origins[1].Credential, s.Egress.Origins[0].Credential = s.Egress.Origins[0].Credential, nil
		}, true},
		{"add unlocked credential to another origin", func(s *v1alpha1.ConnectionSpec) {
			s.Egress.Origins[1].Credential = &v1alpha1.CredentialBinding{CredentialRef: lref(idCred2), In: "header", Name: "Authorization", Format: "{{value}}"}
		}, true},
		{"remove locked origin", func(s *v1alpha1.ConnectionSpec) { s.Egress.Origins = s.Egress.Origins[1:] }, false},
		{"remove locked credential", func(s *v1alpha1.ConnectionSpec) { s.Egress.Origins[0].Credential = nil }, false},
		{"change locked credential", func(s *v1alpha1.ConnectionSpec) { s.Egress.Origins[0].Credential.CredentialRef = lref(idCred2) }, false},
		{"change locked format", func(s *v1alpha1.ConnectionSpec) { s.Egress.Origins[0].Credential.Format = "token {{value}}" }, false},
		{"unlock", func(s *v1alpha1.ConnectionSpec) { s.Egress.Origins[0].Credential.AdminRelate = nil }, false},
		{"lock another origin", func(s *v1alpha1.ConnectionSpec) {
			b := locked()
			b.CredentialRef = lref(idCred2)
			s.Egress.Origins[1].Credential = b
		}, false},
	} {
		after := base()
		tc.mut(after)
		dec := pe.AuthorizeChange(user, view(base()), view(after), flags)
		if dec.Allowed != tc.allow {
			t.Errorf("%s: allowed = %v (reasons %+v), want %v", tc.name, dec.Allowed, dec.Reasons, tc.allow)
		}
	}
}
