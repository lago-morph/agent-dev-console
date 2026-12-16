package authz_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lago-morph/agent-dev-console/pkg/authz"
	"github.com/lago-morph/agent-dev-console/pkg/contracttest"
	"github.com/lago-morph/agent-dev-console/pkg/contracttest/fakes"
	"github.com/lago-morph/agent-dev-console/pkg/core"
)

func newEngine(t *testing.T, d authz.KindDefaults) authz.PolicyEngine {
	t.Helper()
	pe, err := authz.NewPolicyEngine(d)
	if err != nil {
		t.Fatalf("NewPolicyEngine: %v", err)
	}
	return pe
}

func TestPolicyEngineContract(t *testing.T) {
	contracttest.PolicyEngine(t, newEngine)
}

// TestNewPolicyEngine is IT-PE-31 (construction): a missing kind is a
// start-up error naming the Helm key (FR-144); a full map gives an engine.
func TestNewPolicyEngine(t *testing.T) {
	d := contracttest.ShippedKindDefaults()
	delete(d, core.KindEndpoint)
	if _, err := authz.NewPolicyEngine(d); err == nil || !strings.Contains(err.Error(), "defaults.endpoint") {
		t.Errorf("without endpoint: err = %v, want an error naming defaults.endpoint", err)
	}
	delete(d, core.KindGitRepository)
	if _, err := authz.NewPolicyEngine(d); err == nil || !strings.Contains(err.Error(), "defaults.gitrepository") || !strings.Contains(err.Error(), "defaults.endpoint") {
		t.Errorf("without gitrepository and endpoint: err = %v, want both keys named", err)
	}
	if pe, err := authz.NewPolicyEngine(contracttest.ShippedKindDefaults()); err != nil || pe == nil {
		t.Errorf("full map: %v, %v; want an engine", pe, err)
	}
	// The engine keeps its own copy of the defaults.
	d = contracttest.ShippedKindDefaults()
	pe := newEngine(t, d)
	d[core.KindPrompt] = authz.KindDefault{Permissions: core.Flags{AdminEdit: true}}
	user := core.Principal{Subject: "u", Role: core.RoleUser}
	if !pe.AuthorizeChange(user, nil, &fakes.Object{Kind: core.KindPrompt, Name: "p"}, nil).Allowed {
		t.Error("changing the caller's map after construction changed the engine")
	}
}

// TestNoKindSpecialCase is the static part of IT-PE-31: the decision code
// compares no kind with a core.Kind constant and exports no AdminOnlyKinds.
func TestNoKindSpecialCase(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	isKindConst := func(e ast.Expr) bool {
		sel, ok := e.(*ast.SelectorExpr)
		if !ok {
			return false
		}
		x, ok := sel.X.(*ast.Ident)
		return ok && x.Name == "core" && strings.HasPrefix(sel.Sel.Name, "Kind")
	}
	fset := token.NewFileSet()
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		f, err := parser.ParseFile(fset, name, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		if obj := f.Scope.Lookup("AdminOnlyKinds"); obj != nil {
			t.Errorf("%s declares AdminOnlyKinds (withdrawn r6)", name)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.BinaryExpr:
				if (n.Op == token.EQL || n.Op == token.NEQ) && (isKindConst(n.X) || isKindConst(n.Y)) {
					t.Errorf("%s: comparison with a kind constant", fset.Position(n.Pos()))
				}
			case *ast.CaseClause:
				for _, e := range n.List {
					if isKindConst(e) {
						t.Errorf("%s: switch case on a kind constant", fset.Position(e.Pos()))
					}
				}
			}
			return true
		})
	}
}

// TestAssociationMatching covers the matching of step 4 and the adds of
// step 5 beyond the contract suite: role classes, attrs (credential sending
// fields, secretRef), chain multisets and inline items without a target.
func TestAssociationMatching(t *testing.T) {
	pe := newEngine(t, contracttest.ShippedKindDefaults())
	user := core.Principal{Subject: "u", Role: core.RoleUser}
	all := func(core.ObjectRef) (core.Flags, bool) { return core.Flags{}, true }
	connectAll := func(core.ObjectRef) (core.Flags, bool) { return core.Flags{AdminConnect: true}, true }
	cred := func(target string, attrs map[string]string, locked bool) core.Association {
		a := core.Association{Role: "credential.connection", AS: "AS-7", Attrs: attrs, AdminRelate: locked}
		if target != "" {
			a.Target = core.ObjectRef{Kind: core.KindCredential, Name: target}
		}
		return a
	}
	originCred := func(origin, secret string) core.Association {
		return core.Association{Role: "credential.connection[" + origin + "]", AS: "AS-7", Attrs: map[string]string{"secretRef": secret}}
	}
	conn := func(rel ...core.Association) *fakes.Object {
		return &fakes.Object{Kind: core.KindConnection, Name: "c1", Relations: rel}
	}
	prompt := func(i int, name string, locked bool) core.Association {
		return core.Association{Role: "promptChain[" + string(rune('0'+i)) + "]", Target: core.ObjectRef{Kind: core.KindPrompt, Name: name}, AdminRelate: locked}
	}
	text := func(i int, s string, locked bool) core.Association {
		return core.Association{Role: "promptChain[" + string(rune('0'+i)) + "]", Attrs: map[string]string{"text": s}, AdminRelate: locked}
	}
	worker := func(rel ...core.Association) *fakes.Object {
		return &fakes.Object{Kind: core.KindWorker, Name: "w1", Relations: rel}
	}
	header := map[string]string{"in": "header", "name": "Authorization"}
	other := map[string]string{"in": "header", "name": "X-Api-Key"}

	for _, c := range []struct {
		name          string
		before, after *fakes.Object
		flags         authz.TargetFlags
		want          []authz.ReasonCode
	}{
		{"locked credential: sending fields changed", conn(cred("k", header, true)), conn(cred("k", other, true)), all,
			[]authz.ReasonCode{authz.ReasonAdminRelate}},
		{"unlocked credential: sending fields changed", conn(cred("k", header, false)), conn(cred("k", other, false)), all, nil},
		{"locked credential: retargeted", conn(cred("k", header, true)), conn(cred("k2", header, true)), all,
			[]authz.ReasonCode{authz.ReasonAdminRelate}},
		{"locked secretRef: changed (IT-PE-32 b)", conn(cred("", map[string]string{"secretRef": "s/a"}, true)), conn(cred("", map[string]string{"secretRef": "s/b"}, true)), connectAll,
			[]authz.ReasonCode{authz.ReasonAdminRelate, authz.ReasonSecretRefAdminOnly, authz.ReasonSecretRefAdminOnly}},
		{"unlocked secretRef: changed, admin only (IT-PE-32 a, docs/00 §33)", conn(cred("", map[string]string{"secretRef": "s/a"}, false)), conn(cred("", map[string]string{"secretRef": "s/b"}, false)), connectAll,
			[]authz.ReasonCode{authz.ReasonSecretRefAdminOnly, authz.ReasonSecretRefAdminOnly}},
		{"secretRef: set in place of a Credential", conn(cred("k", header, false)), conn(cred("", map[string]string{"secretRef": "s/a"}, false)), all,
			[]authz.ReasonCode{authz.ReasonSecretRefAdminOnly}},
		{"secretRef: replaced by a Credential", conn(cred("", map[string]string{"secretRef": "s/a"}, false)), conn(cred("k", header, false)), all,
			[]authz.ReasonCode{authz.ReasonSecretRefAdminOnly}},
		{"secretRef: added to a new origin", conn(), conn(cred("", map[string]string{"secretRef": "s/a"}, false)), all,
			[]authz.ReasonCode{authz.ReasonSecretRefAdminOnly}},
		{"secretRef: copied to a second origin", conn(cred("", map[string]string{"secretRef": "s/a"}, false)),
			conn(cred("", map[string]string{"secretRef": "s/a"}, false), cred("", map[string]string{"secretRef": "s/a"}, false)), all,
			[]authz.ReasonCode{authz.ReasonSecretRefAdminOnly}},
		{"secretRef: unchanged, sending fields changed", conn(cred("", map[string]string{"secretRef": "s/a", "in": "header"}, false)),
			conn(cred("", map[string]string{"secretRef": "s/a", "in": "query"}, false)), all, nil},
		{"secretRef: unchanged, origin renamed", conn(originCred("api", "s/a")), conn(originCred("github", "s/a")), all, nil},
		{"secretRef: moved between origins", conn(originCred("a", "s/a"), originCred("b", "s/b")), conn(originCred("a", "s/b"), originCred("b", "s/a")), all, nil},
		{"secretRef: same Secret, other key", conn(originCred("api", "s/a")), conn(originCred("api", "s/b")), all,
			[]authz.ReasonCode{authz.ReasonSecretRefAdminOnly, authz.ReasonSecretRefAdminOnly}},
		{"locked credential: unlocked in place", conn(cred("k", header, true)), conn(cred("k", header, false)), all,
			[]authz.ReasonCode{authz.ReasonAdminRelate, authz.ReasonFlagsAdminOnly}},
		{"credential: locked by the user", conn(cred("k", header, false)), conn(cred("k", header, true)), all,
			[]authz.ReasonCode{authz.ReasonFlagsAdminOnly}},
		{"locked secretRef: removed", conn(cred("", map[string]string{"secretRef": "s/a"}, true)), conn(), all,
			[]authz.ReasonCode{authz.ReasonAdminRelate, authz.ReasonSecretRefAdminOnly}},
		{"unlocked secretRef: removed", conn(cred("", map[string]string{"secretRef": "s/a"}, false)), conn(), all,
			[]authz.ReasonCode{authz.ReasonSecretRefAdminOnly}},
		{"locked secretRef: nil and empty attrs are equal", conn(cred("k", nil, true)), conn(cred("k", map[string]string{}, true)), all, nil},
		{"two locked equal chain items: one removed", worker(prompt(0, "p", true), prompt(1, "p", true)), worker(prompt(0, "p", true)), all,
			[]authz.ReasonCode{authz.ReasonAdminRelate}},
		{"locked inline item moved", worker(text(0, "a", true), prompt(1, "p", false)), worker(prompt(0, "p", false), text(1, "a", true)), all, nil},
		{"adminConnect prompt moved in the chain is not an add", worker(prompt(0, "p", false), prompt(1, "q", false)), worker(prompt(0, "q", false), prompt(1, "p", false)), connectAll, nil},
		{"second copy of an adminConnect prompt is an add", worker(prompt(0, "p", false)), worker(prompt(0, "p", false), prompt(1, "p", false)), connectAll,
			[]authz.ReasonCode{authz.ReasonAdminConnect}},
		{"inline item added: no target, no adminConnect", worker(), worker(text(0, "new", false)), connectAll, nil},
		{"nil TargetFlags: add is fail-safe denied", worker(), worker(prompt(0, "p", false)), nil,
			[]authz.ReasonCode{authz.ReasonAdminConnect}},
	} {
		d := pe.AuthorizeChange(user, c.before, c.after, c.flags)
		var got []authz.ReasonCode
		for _, r := range d.Reasons {
			got = append(got, r.Code)
		}
		if d.Allowed != (len(c.want) == 0) || strings.Join(codes(got), ",") != strings.Join(codes(c.want), ",") {
			t.Errorf("%s: allowed=%v reasons=%v, want %v", c.name, d.Allowed, got, c.want)
		}
	}
}

func codes(cs []authz.ReasonCode) []string {
	out := make([]string, len(cs))
	for i, c := range cs {
		out[i] = string(c)
	}
	return out
}

// TestTypedNilIsAPreconditionViolation: a typed nil pointer counts as nil.
func TestTypedNilIsAPreconditionViolation(t *testing.T) {
	pe := newEngine(t, contracttest.ShippedKindDefaults())
	var none *fakes.Object
	for _, role := range []core.Role{core.RoleUser, core.RoleAdmin} {
		p := core.Principal{Subject: "x", Role: role}
		if d := pe.AuthorizeChange(p, none, none, nil); d.Allowed {
			t.Errorf("%s: typed nil before and after allowed", role)
		}
		if d := pe.AuthorizeAction(p, authz.ActionDisplayValue, none); d.Allowed {
			t.Errorf("%s: AuthorizeAction on a typed nil allowed", role)
		}
	}
}
