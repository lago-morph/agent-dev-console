package contracttest

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/lago-morph/agent-dev-console/pkg/authz"
	"github.com/lago-morph/agent-dev-console/pkg/contracttest/fakes"
	"github.com/lago-morph/agent-dev-console/pkg/core"
)

// ShippedKindDefaults are the chart's shipped per-kind defaults (docs/05
// §2.2.1): adminEdit set for Model, Connection, GitRepository, Credential and
// Endpoint, unset for Worker and Prompt; adminConnect unset everywhere.
func ShippedKindDefaults() authz.KindDefaults {
	d := authz.KindDefaults{}
	for _, k := range []core.Kind{core.KindModel, core.KindConnection, core.KindGitRepository, core.KindCredential, core.KindEndpoint} {
		d[k] = authz.KindDefault{Permissions: core.Flags{AdminEdit: true}}
	}
	for _, k := range []core.Kind{core.KindWorker, core.KindPrompt} {
		d[k] = authz.KindDefault{}
	}
	return d
}

var (
	policyAdmin = core.Principal{Subject: "sub-admin", Issuer: "https://idp.test", Role: core.RoleAdmin}
	policyUser  = core.Principal{Subject: "sub-user", Issuer: "https://idp.test", Role: core.RoleUser}
)

// policyFlags is an authz.TargetFlags over a fixed set of objects.
func policyFlags(objs ...*fakes.Object) authz.TargetFlags {
	return func(ref core.ObjectRef) (core.Flags, bool) {
		for _, o := range objs {
			if o.Ref() == ref {
				return o.Flags(), true
			}
		}
		return core.Flags{}, false
	}
}

func modelRef(target string, locked bool) core.Association {
	return core.Association{Target: core.ObjectRef{Kind: core.KindModel, Name: target}, Role: "model", AS: "AS-3", AdminRelate: locked}
}

func chainPrompt(i int, target string, locked bool) core.Association {
	return core.Association{
		Target: core.ObjectRef{Kind: core.KindPrompt, Name: target},
		Role:   fmt.Sprintf("promptChain[%d]", i), AS: "AS-1", AdminRelate: locked,
	}
}

func chainText(i int, text string, locked bool) core.Association {
	return core.Association{
		Role: fmt.Sprintf("promptChain[%d]", i), AS: "AS-2",
		Attrs: map[string]string{"text": text}, AdminRelate: locked,
	}
}

func hasReason(d authz.Decision, code authz.ReasonCode) *authz.DenialReason {
	for i := range d.Reasons {
		if d.Reasons[i].Code == code {
			return &d.Reasons[i]
		}
	}
	return nil
}

func reasonCodes(d authz.Decision) []authz.ReasonCode {
	out := make([]authz.ReasonCode, len(d.Reasons))
	for i, r := range d.Reasons {
		out[i] = r.Code
	}
	return out
}

// PolicyEngineStub holds the cases of the PolicyEngine contract that do not
// depend on a permission rule: an admin is always allowed (FR-003), and a
// violated precondition of AuthorizeChange is a denial, never a panic, for
// user and admin (docs/04 §4.2.2 method table, docs/07 IT-PE-01). The permissive stub of package fakes passes it;
// PolicyEngine includes it.
func PolicyEngineStub(t *testing.T, newEngine func(t *testing.T, d authz.KindDefaults) authz.PolicyEngine) {
	t.Run("AdminIsAlwaysAllowed", func(t *testing.T) {
		pe := newEngine(t, ShippedKindDefaults())
		all := core.Flags{AdminEdit: true, AdminConnect: true}
		model := &fakes.Object{Kind: core.KindModel, Name: "m1", Permissions: all}
		cred := &fakes.Object{Kind: core.KindCredential, Name: "c1", Permissions: all}
		worker := &fakes.Object{Kind: core.KindWorker, Name: "w1", Permissions: all, Relations: []core.Association{modelRef("m1", true)}}
		changed := &fakes.Object{Kind: core.KindWorker, Name: "w1", Relations: []core.Association{modelRef("m2", true)}}
		flags := policyFlags(model, &fakes.Object{Kind: core.KindModel, Name: "m2", Permissions: all})
		for name, d := range map[string]authz.Decision{
			"create of an admin-only kind, flags set":       pe.AuthorizeChange(policyAdmin, nil, model, flags),
			"create with a locked association":              pe.AuthorizeChange(policyAdmin, nil, worker, flags),
			"update: flags, locked association, new target": pe.AuthorizeChange(policyAdmin, worker, changed, flags),
			"delete with adminEdit set":                     pe.AuthorizeChange(policyAdmin, worker, nil, flags),
			"displayValue with adminEdit set":               pe.AuthorizeAction(policyAdmin, authz.ActionDisplayValue, cred),
			"writeValue with adminEdit set":                 pe.AuthorizeAction(policyAdmin, authz.ActionWriteValue, cred),
		} {
			if !d.Allowed || len(d.Reasons) != 0 {
				t.Errorf("%s: admin got %+v, want allowed without reasons", name, d)
			}
		}
		aa := pe.AllowedActions(policyAdmin, worker, flags)
		if !aa.Update || !aa.Delete || !aa.ChangeFlags || !aa.ChangeContainedLists || !aa.EditRelateFlags {
			t.Errorf("AllowedActions for an admin = %+v, want update, delete, changeFlags, changeContainedLists, editRelateFlags", aa)
		}
		if aa := pe.AllowedActions(policyAdmin, cred, flags); !aa.DisplayValue || !aa.WriteValue {
			t.Errorf("AllowedActions for an admin on a Credential = %+v, want displayValue and writeValue", aa)
		}
	})

	t.Run("ViolatedPreconditionIsDenied", func(t *testing.T) {
		pe := newEngine(t, ShippedKindDefaults())
		a := &fakes.Object{Kind: core.KindPrompt, Name: "p1"}
		b := &fakes.Object{Kind: core.KindPrompt, Name: "p2"}
		// docs/07 IT-PE-01: for user and admin.
		for _, p := range []core.Principal{policyUser, policyAdmin} {
			if d := pe.AuthorizeChange(p, nil, nil, policyFlags()); d.Allowed {
				t.Errorf("%s, before and after both nil: allowed, want a fail-safe denial", p.Role)
			}
			if d := pe.AuthorizeChange(p, a, b, policyFlags()); d.Allowed {
				t.Errorf("%s, before and after with different Refs: allowed, want a fail-safe denial", p.Role)
			}
		}
	})
}

// PolicyEngine is the contract suite of authz.PolicyEngine (docs/04 §4.2.2).
// newEngine returns an engine constructed with the given per-kind defaults.
// It carries one case or a few per step of the decision algorithm; the full
// permission matrix (docs/02 §5) is the table-driven test of the PolicyEngine
// epic (docs/10 §4).
//
// The order of Decision.Reasons follows the provisional R0 decision (bead
// adc-mee): byte order of the code, then resource kind and name, then
// association role.
//
// Not covered: DisplayValue / WriteValue of AllowedActions for an object that
// is not a Credential.
//
// No fake runs this suite (bead adc-4jv: a fake PolicyEngine is not wanted).
// Until the real engine lands only PolicyEngineStub has been executed.
func PolicyEngine(t *testing.T, newEngine func(t *testing.T, d authz.KindDefaults) authz.PolicyEngine) {
	PolicyEngineStub(t, newEngine)

	unlocked := &fakes.Object{Kind: core.KindModel, Name: "m-free"}
	connectLocked := &fakes.Object{Kind: core.KindModel, Name: "m-admin", Permissions: core.Flags{AdminConnect: true}}
	flags := policyFlags(unlocked, connectLocked,
		&fakes.Object{Kind: core.KindModel, Name: "m1"}, &fakes.Object{Kind: core.KindModel, Name: "m2"},
		&fakes.Object{Kind: core.KindPrompt, Name: "p1"}, &fakes.Object{Kind: core.KindPrompt, Name: "p2"})
	workerWith := func(perm core.Flags, relations ...core.Association) *fakes.Object {
		return &fakes.Object{Kind: core.KindWorker, Name: "w1", Permissions: perm, Relations: relations}
	}
	allowed := func(t *testing.T, name string, d authz.Decision) {
		t.Helper()
		if !d.Allowed || len(d.Reasons) != 0 {
			t.Errorf("%s: got %v %v, want allowed without reasons", name, d.Allowed, reasonCodes(d))
		}
	}
	denied := func(t *testing.T, name string, d authz.Decision, code authz.ReasonCode) *authz.DenialReason {
		t.Helper()
		r := hasReason(d, code)
		if d.Allowed || r == nil {
			t.Errorf("%s: got allowed=%v reasons=%v, want a denial with reason %s", name, d.Allowed, reasonCodes(d), code)
			return &authz.DenialReason{}
		}
		return r
	}

	t.Run("Create", func(t *testing.T) {
		// Step 1 (FR-010…FR-012, FR-194, DM-INV-07, DM-INV-10).
		pe := newEngine(t, ShippedKindDefaults())
		model := &fakes.Object{Kind: core.KindModel, Name: "m9", Permissions: core.Flags{AdminEdit: true}}
		denied(t, "user creates a kind whose default has adminEdit", pe.AuthorizeChange(policyUser, nil, model, flags), authz.ReasonAdminOnlyKind)
		allowed(t, "user creates a Prompt with the default flags",
			pe.AuthorizeChange(policyUser, nil, &fakes.Object{Kind: core.KindPrompt, Name: "p9"}, flags))
		denied(t, "user creates a Prompt with other flags than the default",
			pe.AuthorizeChange(policyUser, nil, &fakes.Object{Kind: core.KindPrompt, Name: "p9", Permissions: core.Flags{AdminConnect: true}}, flags),
			authz.ReasonFlagsAdminOnly)
		allowed(t, "user creates a Worker containing an unlocked Model",
			pe.AuthorizeChange(policyUser, nil, workerWith(core.Flags{}, modelRef("m-free", false)), flags))
		denied(t, "user creates a Worker with a locked association",
			pe.AuthorizeChange(policyUser, nil, workerWith(core.Flags{}, modelRef("m-free", true)), flags),
			authz.ReasonFlagsAdminOnly)
	})

	t.Run("CreateFollowsTheConfiguredDefaults", func(t *testing.T) {
		// No kind is hard-coded: admin-only creation is the configured
		// adminEdit default of the kind (docs/00 §18.6).
		d := ShippedKindDefaults()
		d[core.KindModel] = authz.KindDefault{}
		d[core.KindPrompt] = authz.KindDefault{Permissions: core.Flags{AdminEdit: true}}
		pe := newEngine(t, d)
		allowed(t, "user creates a Model whose default has no adminEdit",
			pe.AuthorizeChange(policyUser, nil, &fakes.Object{Kind: core.KindModel, Name: "m9"}, flags))
		denied(t, "user creates a Prompt whose default has adminEdit",
			pe.AuthorizeChange(policyUser, nil, &fakes.Object{Kind: core.KindPrompt, Name: "p9", Permissions: core.Flags{AdminEdit: true}}, flags),
			authz.ReasonAdminOnlyKind)
	})

	t.Run("UpdateAndDelete", func(t *testing.T) {
		// Step 2 (FR-014, DM-INV-08) and step 6: delete is governed by the
		// object's own adminEdit only.
		pe := newEngine(t, ShippedKindDefaults())
		free := workerWith(core.Flags{}, modelRef("m1", true))
		locked := workerWith(core.Flags{AdminEdit: true}, modelRef("m1", false))
		allowed(t, "user re-saves an object without adminEdit", pe.AuthorizeChange(policyUser, free, free.DeepCopyObject(), flags))
		allowed(t, "user deletes an object without adminEdit", pe.AuthorizeChange(policyUser, free, nil, flags))
		r := denied(t, "user updates an object with adminEdit", pe.AuthorizeChange(policyUser, locked, locked.DeepCopyObject(), flags), authz.ReasonAdminEdit)
		if r.Resource != locked.Ref() {
			t.Errorf("adminEdit reason names %v, want the object %v", r.Resource, locked.Ref())
		}
		denied(t, "user deletes an object with adminEdit", pe.AuthorizeChange(policyUser, locked, nil, flags), authz.ReasonAdminEdit)
		denied(t, "user changes the flags",
			pe.AuthorizeChange(policyUser, workerWith(core.Flags{}), workerWith(core.Flags{AdminConnect: true}), flags),
			authz.ReasonFlagsAdminOnly)
		denied(t, "user locks an existing association",
			pe.AuthorizeChange(policyUser, workerWith(core.Flags{}, modelRef("m1", false)), workerWith(core.Flags{}, modelRef("m1", true)), flags),
			authz.ReasonFlagsAdminOnly)
	})

	t.Run("AdminRelate", func(t *testing.T) {
		// Step 4 (FR-017, FR-018, FR-020, FR-193, FR-195, DM-INV-12): a locked
		// association may not be removed, retargeted, changed or unlocked by a
		// user; unlocked associations of the same object stay free; a locked
		// chain item may move.
		pe := newEngine(t, ShippedKindDefaults())
		before := workerWith(core.Flags{}, modelRef("m1", true), modelRef("m2", false))
		allowed(t, "user removes the unlocked association",
			pe.AuthorizeChange(policyUser, before, workerWith(core.Flags{}, modelRef("m1", true)), flags))
		r := denied(t, "user removes the locked association",
			pe.AuthorizeChange(policyUser, before, workerWith(core.Flags{}, modelRef("m2", false)), flags), authz.ReasonAdminRelate)
		if r.Resource != before.Ref() {
			t.Errorf("adminRelate reason names %v, want the containing object %v", r.Resource, before.Ref())
		}
		if r.Association == nil || r.Association.Target != (core.ObjectRef{Kind: core.KindModel, Name: "m1"}) {
			t.Errorf("adminRelate reason carries association %+v, want the locked one to Model m1", r.Association)
		}
		denied(t, "user unlocks the association",
			pe.AuthorizeChange(policyUser, before, workerWith(core.Flags{}, modelRef("m1", false), modelRef("m2", false)), flags),
			authz.ReasonAdminRelate)

		chain := workerWith(core.Flags{}, chainPrompt(0, "p1", true), chainText(1, "inline", true), chainPrompt(2, "p2", false))
		allowed(t, "user moves locked chain items",
			pe.AuthorizeChange(policyUser, chain,
				workerWith(core.Flags{}, chainPrompt(0, "p2", false), chainText(1, "inline", true), chainPrompt(2, "p1", true)), flags))
		denied(t, "user edits the text of a locked inline item",
			pe.AuthorizeChange(policyUser, chain,
				workerWith(core.Flags{}, chainPrompt(0, "p1", true), chainText(1, "changed", true), chainPrompt(2, "p2", false)), flags),
			authz.ReasonAdminRelate)
		denied(t, "user removes a locked chain item",
			pe.AuthorizeChange(policyUser, chain,
				workerWith(core.Flags{}, chainText(0, "inline", true), chainPrompt(1, "p2", false)), flags),
			authz.ReasonAdminRelate)
	})

	t.Run("AdminConnect", func(t *testing.T) {
		// Step 5 (FR-015, DM-INV-11): the contained object's adminConnect
		// governs adding it; re-saving an existing association is not an add;
		// flags that cannot be resolved count as set.
		pe := newEngine(t, ShippedKindDefaults())
		empty := workerWith(core.Flags{})
		allowed(t, "user adds an object without adminConnect",
			pe.AuthorizeChange(policyUser, empty, workerWith(core.Flags{}, modelRef("m-free", false)), flags))
		r := denied(t, "user adds an object with adminConnect",
			pe.AuthorizeChange(policyUser, empty, workerWith(core.Flags{}, modelRef("m-admin", false)), flags), authz.ReasonAdminConnect)
		if r.Resource != connectLocked.Ref() {
			t.Errorf("adminConnect reason names %v, want the contained object %v", r.Resource, connectLocked.Ref())
		}
		denied(t, "user retargets an association to an object with adminConnect",
			pe.AuthorizeChange(policyUser, workerWith(core.Flags{}, modelRef("m-free", false)), workerWith(core.Flags{}, modelRef("m-admin", false)), flags),
			authz.ReasonAdminConnect)
		has := workerWith(core.Flags{}, modelRef("m-admin", false))
		allowed(t, "user re-saves an existing association to an object with adminConnect",
			pe.AuthorizeChange(policyUser, has, has.DeepCopyObject(), flags))
		allowed(t, "user removes an association to an object with adminConnect",
			pe.AuthorizeChange(policyUser, has, empty, flags))
		denied(t, "user adds an object whose flags cannot be resolved",
			pe.AuthorizeChange(policyUser, empty, workerWith(core.Flags{}, modelRef("m-unknown", false)), flags), authz.ReasonAdminConnect)
		denied(t, "user creates a Worker containing an object with adminConnect",
			pe.AuthorizeChange(policyUser, nil, workerWith(core.Flags{}, modelRef("m-admin", false)), flags), authz.ReasonAdminConnect)
	})

	t.Run("AllViolationsAreReported", func(t *testing.T) {
		// Decision.Reasons holds all violations, not only the first, and the
		// decision is deterministic.
		pe := newEngine(t, ShippedKindDefaults())
		before := workerWith(core.Flags{AdminEdit: true}, modelRef("m1", true))
		after := workerWith(core.Flags{AdminEdit: true, AdminConnect: true}, modelRef("m-admin", false))
		d := pe.AuthorizeChange(policyUser, before, after, flags)
		for _, code := range []authz.ReasonCode{authz.ReasonAdminEdit, authz.ReasonFlagsAdminOnly, authz.ReasonAdminRelate, authz.ReasonAdminConnect} {
			denied(t, "user changes everything on a locked object", d, code)
		}
		if again := pe.AuthorizeChange(policyUser, before, after, flags); !reflect.DeepEqual(d, again) {
			t.Errorf("two evaluations differ: %+v and %+v", d, again)
		}
		less := func(a, b authz.DenialReason) bool {
			if a.Code != b.Code {
				return a.Code < b.Code
			}
			if a.Resource.Kind != b.Resource.Kind {
				return a.Resource.Kind < b.Resource.Kind
			}
			if a.Resource.Name != b.Resource.Name {
				return a.Resource.Name < b.Resource.Name
			}
			ra, rb := "", ""
			if a.Association != nil {
				ra = a.Association.Role
			}
			if b.Association != nil {
				rb = b.Association.Role
			}
			return ra < rb
		}
		for i := 1; i < len(d.Reasons); i++ {
			if less(d.Reasons[i], d.Reasons[i-1]) {
				t.Errorf("Reasons not sorted by (code, kind, name, role): %v", reasonCodes(d))
				break
			}
		}
	})

	t.Run("AuthorizeAction", func(t *testing.T) {
		// displayValue and writeValue are allowed to exactly those permitted
		// to set the value (FR-016, DM-INV-08, DM-INV-09).
		pe := newEngine(t, ShippedKindDefaults())
		free := &fakes.Object{Kind: core.KindCredential, Name: "c-free"}
		locked := &fakes.Object{Kind: core.KindCredential, Name: "c-admin", Permissions: core.Flags{AdminEdit: true}}
		for _, a := range []authz.Action{authz.ActionDisplayValue, authz.ActionWriteValue} {
			allowed(t, "user, "+string(a)+", Credential without adminEdit", pe.AuthorizeAction(policyUser, a, free))
			denied(t, "user, "+string(a)+", Credential with adminEdit", pe.AuthorizeAction(policyUser, a, locked), authz.ReasonCredentialValue)
		}
	})

	t.Run("AllowedActions", func(t *testing.T) {
		// The UI affordances agree with AuthorizeChange and AuthorizeAction.
		pe := newEngine(t, ShippedKindDefaults())
		free := workerWith(core.Flags{}, modelRef("m1", true), modelRef("m2", false))
		aa := pe.AllowedActions(policyUser, free, flags)
		if !aa.Update || !aa.Delete || !aa.ChangeContainedLists {
			t.Errorf("user, no adminEdit: %+v, want update, delete and changeContainedLists", aa)
		}
		if aa.ChangeFlags || aa.EditRelateFlags {
			t.Errorf("user: %+v, want neither changeFlags nor editRelateFlags (admin only)", aa)
		}
		if len(aa.ProtectedAssociations) != 1 || aa.ProtectedAssociations[0].Target != (core.ObjectRef{Kind: core.KindModel, Name: "m1"}) {
			t.Errorf("ProtectedAssociations = %+v, want the one locked association to Model m1", aa.ProtectedAssociations)
		}
		locked := workerWith(core.Flags{AdminEdit: true}, modelRef("m1", false))
		aa = pe.AllowedActions(policyUser, locked, flags)
		if aa.Update || aa.Delete || aa.ChangeContainedLists || aa.ChangeFlags || aa.EditRelateFlags {
			t.Errorf("user, adminEdit set: %+v, want nothing allowed", aa)
		}
		for _, cred := range []*fakes.Object{
			{Kind: core.KindCredential, Name: "c-free"},
			{Kind: core.KindCredential, Name: "c-admin", Permissions: core.Flags{AdminEdit: true}},
		} {
			aa := pe.AllowedActions(policyUser, cred, flags)
			if want := pe.AuthorizeAction(policyUser, authz.ActionDisplayValue, cred).Allowed; aa.DisplayValue != want {
				t.Errorf("%s: DisplayValue = %v, AuthorizeAction says %v", cred.Name, aa.DisplayValue, want)
			}
			if want := pe.AuthorizeAction(policyUser, authz.ActionWriteValue, cred).Allowed; aa.WriteValue != want {
				t.Errorf("%s: WriteValue = %v, AuthorizeAction says %v", cred.Name, aa.WriteValue, want)
			}
		}
	})
}
