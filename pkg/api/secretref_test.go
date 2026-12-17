package api

import (
	"strings"
	"testing"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/authz"
	"github.com/lago-morph/agent-dev-console/pkg/core"
)

// Only admins set, change or remove a secretRef in any credential slot
// (docs/00 §33, FR-048, bead adc-0ob.6).

// userKinds is the real PolicyEngine with Model, Connection, GitRepository
// and Endpoint user-creatable (their default adminEdit unset), so that the
// secretRef rule is the only one in play.
func userKinds(d *Deps) {
	kd := shippedDefaults()
	for _, k := range []core.Kind{core.KindModel, core.KindConnection, core.KindGitRepository, core.KindEndpoint} {
		v := kd[k]
		v.Permissions = core.Flags{}
		kd[k] = v
	}
	pe, err := authz.NewPolicyEngine(kd)
	if err != nil {
		panic(err)
	}
	d.KindDefaults, d.Policy = kd, pe
}

// secretRefKind is one kind with a credential slot: its plural, the
// violation role of the slot, and a write body for a description and a slot
// (JSON members of the slot, e.g. `"secretRef":{...}`).
type secretRefKind struct {
	plural, role string
	body         func(name, desc, slot string) string
}

var secretRefKinds = []secretRefKind{
	{"models", "credential.inference", func(name, desc, slot string) string {
		return `{"metadata":{"name":"` + name + `"},"spec":{"description":"` + desc + `","provider":"anthropic","modelId":"claude-sonnet-4-5","baseUrl":"https://api.anthropic.com",` + slot + `}}`
	}},
	{"connections", "credential.connection[api]", func(name, desc, slot string) string {
		return `{"metadata":{"name":"` + name + `"},"spec":{"description":"` + desc + `","egress":{"origins":[{"name":"api","origin":"https://api.example.com","credential":{` + slot + `}}]}}}`
	}},
	{"gitrepositories", "credential.gitRepository", func(name, desc, slot string) string {
		return `{"metadata":{"name":"` + name + `"},"spec":{"description":"` + desc + `","url":"https://github.com/example/repo","auth":{"scheme":"bearer",` + slot + `}}}`
	}},
	{"endpoints", "credential.endpoint", func(name, desc, slot string) string {
		return `{"metadata":{"name":"` + name + `"},"spec":{"description":"` + desc + `","type":"bearer-token",` + slot + `}}`
	}},
}

const (
	slotSecret      = `"secretRef":{"name":"s","key":"v"}`
	slotOtherSecret = `"secretRef":{"name":"adc-gitops-token","key":"token"}`
	slotCredential  = `"credentialRef":{"name":"ep-token"}`
)

// TestSecretRefAdminOnly: per kind with a credential slot, a user's create
// or update that sets, changes or removes a secretRef is 403
// secretRefAdminOnly naming the object and the slot, and nothing is
// committed; the same request by an admin succeeds; a user may edit an
// object whose secretRef stays unchanged and may use a Credential.
func TestSecretRefAdminOnly(t *testing.T) {
	h := newHarness(t, userKinds)
	createAll(t, h)
	for _, k := range secretRefKinds {
		t.Run(k.plural, func(t *testing.T) {
			path := "/api/v1/" + k.plural
			// Names are unique across kinds (DM-INV-04).
			uSecret, uCred, aSecret := k.plural[:4]+"-u-secret", k.plural[:4]+"-u-cred", k.plural[:4]+"-a-secret"
			denied := func(what, method, url, body string) {
				t.Helper()
				head := h.headCommit()
				p := expect(t, h.write(method, url, body, "", asAlice), 403, codeForbidden)
				if got := violations(t, p); got != "secretRefAdminOnly:"+k.role && got != "secretRefAdminOnly:"+k.role+",secretRefAdminOnly:"+k.role {
					t.Errorf("%s: violations %s", what, got)
				}
				if v := (*p.Violations)[0]; v.Resource.Name == "" || v.Association == nil || v.Association.Target != nil {
					t.Errorf("%s: violation %s, want the object and a slot without target", what, mustJSON(t, v))
				}
				if h.headCommit() != head {
					t.Errorf("%s: a denied write committed", what)
				}
			}

			// Create: a user may use a Credential, not a secretRef.
			denied("user creates with a secretRef", "POST", path, k.body(uSecret, "", slotSecret))
			expect(t, h.write("POST", path, k.body(uCred, "", slotCredential), "", asAlice), 201, "")
			expect(t, h.write("POST", path, k.body(aSecret, "", slotSecret), "", asBob), 201, "")

			// Update of a user-editable object that has a secretRef.
			obj := path + "/" + aSecret
			expect(t, h.write("PUT", obj, k.body(aSecret, "edited by a user", slotSecret), "", asAlice), 200, "")
			denied("user changes the secretRef", "PUT", obj, k.body(aSecret, "", slotOtherSecret))
			denied("user replaces the secretRef by a Credential", "PUT", obj, k.body(aSecret, "", slotCredential))
			denied("user sets a secretRef in place of a Credential", "PUT", path+"/"+uCred, k.body(uCred, "", slotSecret))
			// Acting as user, an admin gets the user's decision (docs/00 §28).
			if r := h.write("PUT", obj, k.body(aSecret, "", slotOtherSecret), "", actAs(asBob, "user")); r.StatusCode != 403 {
				t.Errorf("admin acting as user changes the secretRef: %d", r.StatusCode)
			}

			// An admin may change, remove and set it.
			expect(t, h.write("PUT", obj, k.body(aSecret, "", slotOtherSecret), "", asBob), 200, "")
			expect(t, h.write("PUT", obj, k.body(aSecret, "", slotCredential), "", asBob), 200, "")
			expect(t, h.write("PUT", path+"/"+uCred, k.body(uCred, "", slotSecret), "", asBob), 200, "")
		})
	}

	// Removing a Connection origin that carries a secretRef removes the secretRef.
	expect(t, h.write("PUT", "/api/v1/connections/conn-u-cred",
		`{"metadata":{"name":"conn-u-cred"},"spec":{"egress":{"origins":[{"name":"other","origin":"https://other.example.com"}]}}}`, "", asAlice), 403, codeForbidden)
	// Renaming the origin that carries it keeps it (like an Admin relate lock, DM-INV-12).
	expect(t, h.write("PUT", "/api/v1/connections/conn-u-cred",
		`{"metadata":{"name":"conn-u-cred"},"spec":{"egress":{"origins":[{"name":"renamed","origin":"https://api.example.com","credential":{`+slotSecret+`}}]}}}`, "", asAlice), 200, "")
}

// TestSecretRefAdminOnlyPatch: the secretRef rule holds for a JSON Merge
// Patch (E7) too, which reaches the PolicyEngine through the same Build as
// PUT: a user's patch that sets, changes or removes a secretRef is 403
// secretRefAdminOnly and commits nothing; a user's patch of another field,
// or a rename, of an object whose secretRef stays unchanged succeeds.
func TestSecretRefAdminOnlyPatch(t *testing.T) {
	h := newHarness(t, userKinds)
	createAll(t, h)
	denied := func(what, url, patch string) {
		t.Helper()
		head := h.headCommit()
		p := expect(t, h.write("PATCH", url, patch, "", asAlice), 403, codeForbidden)
		// A changed slot is one reason for the added and one for the removed secretRef.
		for _, v := range strings.Split(violations(t, p), ",") {
			if v != "secretRefAdminOnly:credential.gitRepository" && v != "secretRefAdminOnly:credential.inference" {
				t.Errorf("%s: violation %s", what, v)
			}
		}
		if h.headCommit() != head {
			t.Errorf("%s: a denied patch committed", what)
		}
	}
	// The fixture GitRepository "repo" carries a secretRef an admin set.
	denied("user patches another secretRef", "/api/v1/gitrepositories/repo",
		`{"spec":{"auth":{"secretRef":{"name":"adc-gitops-token","key":"token"}}}}`)
	denied("user patches the secretRef away", "/api/v1/gitrepositories/repo",
		`{"spec":{"auth":{"secretRef":null,"credentialRef":{"name":"ep-token"}}}}`)
	// The fixture Model "alpha" uses a Credential: a user may not patch a secretRef in.
	denied("user patches a secretRef in", "/api/v1/models/alpha",
		`{"spec":{"credentialRef":null,"secretRef":{"name":"adc-oidc-client-secret","key":"value"}}}`)

	expect(t, h.write("PATCH", "/api/v1/gitrepositories/repo", `{"spec":{"description":"edited by a user"}}`, "", asAlice), 200, "")
	expect(t, h.write("PATCH", "/api/v1/gitrepositories/repo", `{"metadata":{"name":"repo-renamed"}}`, "", asAlice), 200, "")
	if a := h.stored(core.ObjectRef{Kind: core.KindGitRepository, Name: "repo-renamed"}).Spec.(*v1alpha1.GitRepositorySpec).Auth; a == nil || a.SecretRef == nil || a.SecretRef.Name != "git-token" {
		t.Errorf("secretRef after a user's rename: %+v", a)
	}
	// An admin may patch it.
	expect(t, h.write("PATCH", "/api/v1/gitrepositories/repo-renamed",
		`{"spec":{"auth":{"secretRef":{"name":"git-token-2","key":"token"}}}}`, "", asBob), 200, "")
}
