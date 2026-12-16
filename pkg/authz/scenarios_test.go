package authz_test

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/lago-morph/agent-dev-console/pkg/authz"
	"github.com/lago-morph/agent-dev-console/pkg/contracttest"
	"github.com/lago-morph/agent-dev-console/pkg/core"
)

type want struct {
	code     authz.ReasonCode
	resource core.ObjectRef
	role     string // association role; "" = no association
}

func checkReasons(t *testing.T, name string, d authz.Decision, w []want) {
	t.Helper()
	var got []want
	for _, r := range d.Reasons {
		g := want{code: r.Code, resource: r.Resource}
		if r.Association != nil {
			g.role = r.Association.Role
		}
		got = append(got, g)
	}
	if d.Allowed != (len(w) == 0) || !reflect.DeepEqual(got, w) {
		t.Errorf("%s: allowed=%v reasons=%+v, want %+v", name, d.Allowed, got, w)
	}
}

// chain builds Prompt chain items: "p:<name>" is a promptRef, "t:<text>" an
// inline item; a trailing "!" locks the item.
func chain(items ...string) []core.Association {
	out := make([]core.Association, len(items))
	for i, it := range items {
		locked := it[len(it)-1] == '!'
		if locked {
			it = it[:len(it)-1]
		}
		a := core.Association{Role: fmt.Sprintf("promptChain[%d]", i), AdminRelate: locked}
		if it[:2] == "p:" {
			a.Target = ref(core.KindPrompt, it[2:])
		} else {
			a.Attrs = map[string]string{"text": it[2:]}
		}
		out[i] = a
	}
	return out
}

// TestPromptChainLocks is IT-PE-07: locks per chain entry, duplicates as a
// multiset, locked entries movable.
func TestPromptChainLocks(t *testing.T) {
	pe := newEngine(t, contracttest.ShippedKindDefaults())
	w := ref(core.KindWorker, "w")
	prompts := flagsOf(obj(core.KindPrompt, "p-safety", core.Flags{}), obj(core.KindPrompt, "p-base", core.Flags{}), obj(core.KindPrompt, "p-style", core.Flags{}))
	before := obj(core.KindWorker, "w", core.Flags{}, chain("p:p-safety!", "t:A!", "t:B", "p:p-base", "p:p-safety")...)
	for _, c := range []struct {
		name  string
		after []string
		want  []want
	}{
		{"(a) insert p-style", []string{"p:p-safety!", "t:A!", "p:p-style", "t:B", "p:p-base", "p:p-safety"}, nil},
		{"(b) move p-base to the front", []string{"p:p-base", "p:p-safety!", "t:A!", "t:B", "p:p-safety"}, nil},
		{"(c) remove the unlocked p-safety", []string{"p:p-safety!", "t:A!", "t:B", "p:p-base"}, nil},
		{"(d) remove B", []string{"p:p-safety!", "t:A!", "p:p-base", "p:p-safety"}, nil},
		{"(e) edit the text of B", []string{"p:p-safety!", "t:A!", "t:B2", "p:p-base", "p:p-safety"}, nil},
		{"(f) swap p-safety! and p-base", []string{"p:p-base", "t:A!", "t:B", "p:p-safety!", "p:p-safety"}, nil},
		{"(g) move A! to the end", []string{"p:p-safety!", "t:B", "p:p-base", "p:p-safety", "t:A!"}, nil},
		{"(h) remove p-safety!", []string{"t:A!", "t:B", "p:p-base", "p:p-safety"},
			[]want{{authz.ReasonAdminRelate, w, "promptChain[0]"}}},
		{"(i) edit the text of A!", []string{"p:p-safety!", "t:A2!", "t:B", "p:p-base", "p:p-safety"},
			[]want{{authz.ReasonAdminRelate, w, "promptChain[1]"}}},
		{"(j) replace p-safety! by p-style", []string{"p:p-style", "t:A!", "t:B", "p:p-base", "p:p-safety"},
			[]want{{authz.ReasonAdminRelate, w, "promptChain[0]"}}},
		{"(k) clear the flag on A!", []string{"p:p-safety!", "t:A", "t:B", "p:p-base", "p:p-safety"},
			[]want{{authz.ReasonAdminRelate, w, "promptChain[1]"}, {authz.ReasonFlagsAdminOnly, w, "promptChain[1]"}}},
		{"(l) set the flag on B", []string{"p:p-safety!", "t:A!", "t:B!", "p:p-base", "p:p-safety"},
			[]want{{authz.ReasonFlagsAdminOnly, w, "promptChain[2]"}}},
	} {
		after := obj(core.KindWorker, "w", core.Flags{}, chain(c.after...)...)
		checkReasons(t, c.name, pe.AuthorizeChange(matrixUser, before, after, prompts), c.want)
		checkReasons(t, c.name+", admin", pe.AuthorizeChange(matrixAdmin, before, after, prompts), nil)
	}
}

// TestPolicyScenarios covers IT-PE-02, -03, -08, -10, -20, -21, -24 and -28.
func TestPolicyScenarios(t *testing.T) {
	pe := newEngine(t, contracttest.ShippedKindDefaults())
	w := ref(core.KindWorker, "w")
	open := core.Flags{}
	model := func(name string, locked bool) core.Association {
		return assoc("model", ref(core.KindModel, name), locked, nil)
	}
	sub := func(name string, locked bool) core.Association {
		return assoc("endpoint", ref(core.KindEndpoint, name), locked, nil)
	}
	known := flagsOf(
		obj(core.KindModel, "alpha", open), obj(core.KindModel, "beta", open),
		obj(core.KindModel, "fable", core.Flags{AdminConnect: true}),
		obj(core.KindPrompt, "p", open),
		obj(core.KindEndpoint, "ep-open", open), obj(core.KindEndpoint, "ep-locked", core.Flags{AdminConnect: true}))

	// IT-PE-02: unresolvable contained-object flags.
	checkReasons(t, "IT-PE-02 add ghost", pe.AuthorizeChange(matrixUser, obj(core.KindWorker, "w", open), obj(core.KindWorker, "w", open, model("ghost", false)), known),
		[]want{{authz.ReasonAdminConnect, ref(core.KindModel, "ghost"), "model"}})
	checkReasons(t, "IT-PE-02 remove ghost", pe.AuthorizeChange(matrixUser, obj(core.KindWorker, "w", open, model("ghost", false)), obj(core.KindWorker, "w", open), known), nil)
	checkReasons(t, "IT-PE-02 remove locked ghost", pe.AuthorizeChange(matrixUser, obj(core.KindWorker, "w", open, model("ghost", true)), obj(core.KindWorker, "w", open), known),
		[]want{{authz.ReasonAdminRelate, w, "model"}})

	// IT-PE-03: the crafted request of docs/04 §5.8, deterministic, with
	// shuffled association order.
	pChain := assoc("promptChain[0]", ref(core.KindPrompt, "p"), true, nil)
	before := obj(core.KindWorker, "w", open, pChain, model("alpha", true))
	after := obj(core.KindWorker, "w", core.Flags{AdminEdit: true}, model("alpha", true), model("fable", false))
	shuffled := obj(core.KindWorker, "w", core.Flags{AdminEdit: true}, model("fable", false), model("alpha", true))
	exp := []want{
		{authz.ReasonAdminConnect, ref(core.KindModel, "fable"), "model"},
		{authz.ReasonAdminRelate, w, "promptChain[0]"},
		{authz.ReasonFlagsAdminOnly, w, ""},
	}
	first := pe.AuthorizeChange(matrixUser, before, after, known)
	checkReasons(t, "IT-PE-03", first, exp)
	for i := 0; i < 1000; i++ {
		if d := pe.AuthorizeChange(matrixUser, before, after, known); !reflect.DeepEqual(d, first) {
			t.Fatalf("IT-PE-03: evaluation %d differs", i)
		}
	}
	checkReasons(t, "IT-PE-03 shuffled", pe.AuthorizeChange(matrixUser, before, shuffled, known), exp)

	// IT-PE-08: re-saving an existing association to an adminConnect object.
	has := obj(core.KindWorker, "w", open, model("fable", false))
	edited := obj(core.KindWorker, "w", open, model("fable", false))
	edited.Content = "new description"
	checkReasons(t, "IT-PE-08", pe.AuthorizeChange(matrixUser, has, edited, known), nil)

	// IT-PE-10 / IT-PE-26: delete is decided by adminEdit only.
	checkReasons(t, "IT-PE-10 (a) delete with locked relationships", pe.AuthorizeChange(matrixUser, obj(core.KindWorker, "w", open, model("alpha", true), sub("ep-open", true)), nil, known), nil)
	checkReasons(t, "IT-PE-10 (d) delete with adminEdit", pe.AuthorizeChange(matrixUser, obj(core.KindWorker, "w", core.Flags{AdminEdit: true}), nil, known),
		[]want{{authz.ReasonAdminEdit, w, ""}})

	// IT-PE-20: composite FR-019.
	add := func(f core.Flags, rel ...core.Association) (core.Object, core.Object) {
		return obj(core.KindWorker, "w", f, append([]core.Association{model("alpha", true)}, rel...)...),
			obj(core.KindWorker, "w", f, append(rel, model("beta", false))...)
	}
	b, a := add(core.Flags{AdminEdit: true})
	checkReasons(t, "IT-PE-20 (c) adminEdit and a locked removal", pe.AuthorizeChange(matrixUser, b, a, known),
		[]want{{authz.ReasonAdminEdit, w, ""}, {authz.ReasonAdminRelate, w, "model"}})
	b, a = add(open)
	checkReasons(t, "IT-PE-20 (b) locked removal only", pe.AuthorizeChange(matrixUser, b, a, known),
		[]want{{authz.ReasonAdminRelate, w, "model"}})
	checkReasons(t, "IT-PE-20 (e) locks never block adds",
		pe.AuthorizeChange(matrixUser, obj(core.KindWorker, "w", open, model("alpha", true)), obj(core.KindWorker, "w", open, model("alpha", true), model("beta", false)), known), nil)

	// IT-PE-21: ProtectedAssociations.
	relSrc := obj(core.KindWorker, "w", open, pChain, model("alpha", true), sub("ep-open", true), model("beta", false))
	aa := pe.AllowedActions(matrixUser, relSrc, known)
	if !aa.ChangeContainedLists || len(aa.ProtectedAssociations) != 3 || aa.EditRelateFlags {
		t.Errorf("IT-PE-21 user: %+v, want changeContainedLists, the 3 locked associations, no editRelateFlags", aa)
	}
	for _, p := range aa.ProtectedAssociations {
		if p.Source != w || !p.AdminRelate {
			t.Errorf("IT-PE-21: protected %+v, want a locked association of the Worker", p)
		}
	}
	if aa := pe.AllowedActions(matrixAdmin, relSrc, known); len(aa.ProtectedAssociations) != 0 || !aa.EditRelateFlags {
		t.Errorf("IT-PE-21 admin: %+v, want no protected associations and editRelateFlags", aa)
	}

	// IT-PE-24: subscribe / unsubscribe.
	empty := obj(core.KindWorker, "w", open)
	checkReasons(t, "IT-PE-24 (a)", pe.AuthorizeChange(matrixUser, empty, obj(core.KindWorker, "w", open, sub("ep-open", false)), known), nil)
	checkReasons(t, "IT-PE-24 (b)", pe.AuthorizeChange(matrixUser, empty, obj(core.KindWorker, "w", open, sub("ep-locked", false)), known),
		[]want{{authz.ReasonAdminConnect, ref(core.KindEndpoint, "ep-locked"), "endpoint"}})
	checkReasons(t, "IT-PE-24 (c)", pe.AuthorizeChange(matrixUser, relSrc, obj(core.KindWorker, "w", open, append(relSrc.Relations, sub("ep-x", false))...), flagsOf(obj(core.KindEndpoint, "ep-x", open))), nil)
	checkReasons(t, "IT-PE-24 (d)", pe.AuthorizeChange(matrixUser, obj(core.KindWorker, "w", open, sub("ep-locked", false)), empty, known), nil)
	checkReasons(t, "IT-PE-24 (e)", pe.AuthorizeChange(matrixUser, obj(core.KindWorker, "w", open, sub("ep-open", true)), empty, known),
		[]want{{authz.ReasonAdminRelate, w, "endpoint"}})

	// IT-PE-28: variant K (Endpoint and Credential user-creatable).
	k := contracttest.ShippedKindDefaults()
	k[core.KindEndpoint] = authz.KindDefault{}
	k[core.KindCredential] = authz.KindDefault{}
	peK := newEngine(t, k)
	checkReasons(t, "IT-PE-28 (a) Endpoint", peK.AuthorizeChange(matrixUser, nil, obj(core.KindEndpoint, "e", open), known), nil)
	checkReasons(t, "IT-PE-28 (b) Credential", peK.AuthorizeChange(matrixUser, nil, obj(core.KindCredential, "c", open), known), nil)
	checkReasons(t, "IT-PE-28 (c) with adminEdit", peK.AuthorizeChange(matrixUser, nil, obj(core.KindEndpoint, "e", core.Flags{AdminEdit: true}), known),
		[]want{{authz.ReasonFlagsAdminOnly, ref(core.KindEndpoint, "e"), ""}})
	checkReasons(t, "IT-PE-28 (d) Model", peK.AuthorizeChange(matrixUser, nil, obj(core.KindModel, "m", core.Flags{AdminEdit: true}), known),
		[]want{{authz.ReasonAdminOnlyKind, ref(core.KindModel, "m"), ""}})
	ep := func(locked bool) core.Object {
		return obj(core.KindEndpoint, "e", open, assoc("credential.endpoint", ref(core.KindCredential, "c1"), locked, nil))
	}
	retarget := obj(core.KindEndpoint, "e", open, assoc("credential.endpoint", ref(core.KindCredential, "c2"), true, nil))
	checkReasons(t, "IT-PE-28 (f) locked credential", peK.AuthorizeChange(matrixUser, ep(true), retarget, flagsOf(obj(core.KindCredential, "c2", open))),
		[]want{{authz.ReasonAdminRelate, ref(core.KindEndpoint, "e"), "credential.endpoint"}})
}

// TestSecretRefAdminOnly is IT-PE-32 as revised by docs/00 §33: in every
// credential slot only an admin sets, changes or removes a secretRef; the
// reason names the containing object and the slot. An unchanged secretRef
// does not block a user's other edits; delete stays adminEdit only.
func TestSecretRefAdminOnly(t *testing.T) {
	k := contracttest.ShippedKindDefaults()
	for _, kind := range []core.Kind{core.KindModel, core.KindConnection, core.KindGitRepository, core.KindEndpoint} {
		k[kind] = authz.KindDefault{} // variant K: users may create and edit these kinds
	}
	pe := newEngine(t, k)
	open := core.Flags{}
	cred := obj(core.KindCredential, "c1", open)
	known := flagsOf(cred)
	for _, kind := range []core.Kind{core.KindModel, core.KindConnection, core.KindGitRepository, core.KindEndpoint} {
		role := slotRole[kind]
		x := ref(kind, "x")
		secret := func(s string) core.Object { return obj(kind, "x", open, secretRefSlot(kind, s)) }
		byCred := obj(kind, "x", open, assoc(role, cred.Ref(), false, nil))
		none := obj(kind, "x", open)
		slot := []want{{authz.ReasonSecretRefAdminOnly, x, role}}

		checkReasons(t, string(kind)+" user creates with a secretRef", pe.AuthorizeChange(matrixUser, nil, secret("s/v"), known), slot)
		checkReasons(t, string(kind)+" user creates with a Credential", pe.AuthorizeChange(matrixUser, nil, byCred, known), nil)
		checkReasons(t, string(kind)+" user sets a secretRef", pe.AuthorizeChange(matrixUser, byCred, secret("s/v"), known), slot)
		checkReasons(t, string(kind)+" user adds a secretRef", pe.AuthorizeChange(matrixUser, none, secret("s/v"), known), slot)
		checkReasons(t, string(kind)+" user changes a secretRef", pe.AuthorizeChange(matrixUser, secret("s/v"), secret("adc-gitops-token/token"), known),
			[]want{{authz.ReasonSecretRefAdminOnly, x, role}, {authz.ReasonSecretRefAdminOnly, x, role}})
		checkReasons(t, string(kind)+" user removes a secretRef", pe.AuthorizeChange(matrixUser, secret("s/v"), byCred, known), slot)
		edited := obj(kind, "x", open, secretRefSlot(kind, "s/v"))
		edited.Content = "new description"
		checkReasons(t, string(kind)+" user edits around an unchanged secretRef", pe.AuthorizeChange(matrixUser, secret("s/v"), edited, known), nil)
		checkReasons(t, string(kind)+" user deletes an object with a secretRef", pe.AuthorizeChange(matrixUser, secret("s/v"), nil, known), nil)
		checkReasons(t, string(kind)+" acting admin changes a secretRef", pe.AuthorizeChange(matrixActing, byCred, secret("s/v"), known), slot)
		for name, d := range map[string]authz.Decision{
			"creates": pe.AuthorizeChange(matrixAdmin, nil, secret("s/v"), known),
			"sets":    pe.AuthorizeChange(matrixAdmin, byCred, secret("s/v"), known),
			"changes": pe.AuthorizeChange(matrixAdmin, secret("s/v"), secret("t/v"), known),
			"removes": pe.AuthorizeChange(matrixAdmin, secret("s/v"), byCred, known),
		} {
			checkReasons(t, fmt.Sprintf("%s admin %s a secretRef", kind, name), d, nil)
		}
	}
}
