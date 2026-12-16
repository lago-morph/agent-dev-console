package authz_test

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"sigs.k8s.io/yaml"

	"github.com/lago-morph/agent-dev-console/pkg/authz"
	"github.com/lago-morph/agent-dev-console/pkg/contracttest/fakes"
	"github.com/lago-morph/agent-dev-console/pkg/core"
)

var (
	matrixAdmin = core.Principal{Subject: "alice", Role: core.RoleAdmin}
	matrixUser  = core.Principal{Subject: "bob", Role: core.RoleUser}
	// matrixActing is the admin acting as user (X-ADC-Act-As: user; docs/00
	// §28, FR-241): every cell must decide as for the user.
	matrixActing, _ = authz.ActAs(matrixAdmin, "user")
)

type matrixRow struct {
	Kind   core.Kind `json:"kind"`
	Action string    `json:"action"`
	Admin  string    `json:"admin"`
	Unset  string    `json:"unset"`
	Set    string    `json:"set"`
	Deny   string    `json:"deny"`
}

// loadKindDefaults reads a Helm-shaped defaults file (defaults.<kind>).
func loadKindDefaults(t *testing.T, name string) authz.KindDefaults {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "policy", "kinddefaults", name))
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]struct {
		Permissions core.Flags `json:"permissions"`
	}
	if err := yaml.UnmarshalStrict(b, &raw); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	kinds := map[string]core.Kind{}
	for _, k := range []core.Kind{core.KindWorker, core.KindPrompt, core.KindModel, core.KindConnection, core.KindGitRepository, core.KindCredential, core.KindEndpoint} {
		kinds[strings.ToLower(string(k))] = k
	}
	d := authz.KindDefaults{}
	for key, v := range raw {
		k, ok := kinds[key]
		if !ok {
			t.Fatalf("%s: unknown kind key %q", name, key)
		}
		d[k] = authz.KindDefault{Permissions: v.Permissions}
	}
	return d
}

// scenario is one matrix cell made concrete: a change (before / after, either
// may be nil) or an action on obj.
type scenario struct {
	before, after core.Object
	action        authz.Action
	obj           core.Object
	flags         authz.TargetFlags
}

func obj(kind core.Kind, name string, f core.Flags, rel ...core.Association) *fakes.Object {
	return &fakes.Object{Kind: kind, Name: name, Permissions: f, Relations: rel}
}

func assoc(role string, target core.ObjectRef, locked bool, attrs map[string]string) core.Association {
	return core.Association{Role: role, Target: target, AdminRelate: locked, Attrs: attrs}
}

func ref(kind core.Kind, name string) core.ObjectRef { return core.ObjectRef{Kind: kind, Name: name} }

// flagsOf resolves the flags of the given objects; others are unresolvable.
func flagsOf(objs ...*fakes.Object) authz.TargetFlags {
	return func(r core.ObjectRef) (core.Flags, bool) {
		for _, o := range objs {
			if o.Ref() == r {
				return o.Flags(), true
			}
		}
		return core.Flags{}, false
	}
}

// containerOf is where an object of each kind is attached ("connect"):
// container kind and association role (docs/05 §1.3). No MVP association
// contains a Worker; its row checks the kind-agnostic rule with a Worker
// container and the role "worker".
var containerOf = map[core.Kind]struct {
	kind core.Kind
	role string
}{
	core.KindWorker:        {core.KindWorker, "worker"},
	core.KindPrompt:        {core.KindWorker, "promptChain[0]"},
	core.KindModel:         {core.KindWorker, "model"},
	core.KindConnection:    {core.KindWorker, "connection"},
	core.KindGitRepository: {core.KindWorker, "gitRepository"},
	core.KindEndpoint:      {core.KindWorker, "endpoint"},
	core.KindCredential:    {core.KindModel, "credential.inference"},
}

// relateEdit is the relationship each container kind holds for its
// relate-edit row, before and after the user's change.
func relateEdit(kind core.Kind, locked bool) (before, after core.Association) {
	switch kind {
	case core.KindWorker: // change one Model reference
		return assoc("model", ref(core.KindModel, "m1"), locked, nil), assoc("model", ref(core.KindModel, "m2"), locked, nil)
	case core.KindConnection: // change how the credential is sent (FR-193)
		return assoc("credential.connection", ref(core.KindCredential, "c1"), locked, map[string]string{"in": "header", "name": "Authorization"}),
			assoc("credential.connection", ref(core.KindCredential, "c1"), locked, map[string]string{"in": "header", "name": "X-Api-Key"})
	case core.KindGitRepository: // change the auth scheme
		return assoc("credential.gitRepository", ref(core.KindCredential, "c1"), locked, map[string]string{"scheme": "basic"}),
			assoc("credential.gitRepository", ref(core.KindCredential, "c1"), locked, map[string]string{"scheme": "bearer"})
	case core.KindModel:
		return assoc("credential.inference", ref(core.KindCredential, "c1"), locked, nil), assoc("credential.inference", ref(core.KindCredential, "c2"), locked, nil)
	case core.KindEndpoint:
		return assoc("credential.endpoint", ref(core.KindCredential, "c1"), locked, nil), assoc("credential.endpoint", ref(core.KindCredential, "c2"), locked, nil)
	}
	return core.Association{}, core.Association{}
}

// slotRole is the role of each container kind's credential slot (docs/05
// §1.3 AS-6, AS-7, AS-9, AS-12).
var slotRole = map[core.Kind]string{
	core.KindModel:         "credential.inference",
	core.KindConnection:    "credential.connection[api]",
	core.KindGitRepository: "credential.gitRepository",
	core.KindEndpoint:      "credential.endpoint",
}

// secretRefSlot is a credential slot naming the Kubernetes Secret s.
func secretRefSlot(k core.Kind, s string) core.Association {
	return assoc(slotRole[k], core.ObjectRef{}, false, map[string]string{"secretRef": s})
}

// build makes the scenario of one row for "flag set" = set. d is the
// configured defaults (create only).
func build(t *testing.T, r matrixRow, set bool, d authz.KindDefaults) scenario {
	t.Helper()
	open := core.Flags{}
	gov := core.Flags{AdminEdit: set}
	k := r.Kind
	switch r.Action {
	case "create":
		return scenario{after: obj(k, "new", d[k].Permissions), flags: flagsOf()}
	case "update", "enable-disable":
		b := obj(k, "x", gov)
		a := obj(k, "x", gov)
		a.Content = "changed" // description, type, side flags: fields of the object itself
		return scenario{before: b, after: a, flags: flagsOf()}
	case "delete":
		return scenario{before: obj(k, "x", gov), flags: flagsOf()}
	case "change-flags":
		// "user (flag set)": the object also has adminEdit set.
		return scenario{before: obj(k, "x", gov), after: obj(k, "x", core.Flags{AdminEdit: set, AdminConnect: true}), flags: flagsOf()}
	case "connect", "subscribe":
		target := obj(k, "t", core.Flags{AdminConnect: set})
		role := containerOf[k]
		if r.Action == "subscribe" {
			target = obj(core.KindEndpoint, "e", core.Flags{AdminConnect: set})
			role = containerOf[core.KindEndpoint]
		}
		c := obj(role.kind, "container", open)
		return scenario{before: c, after: obj(role.kind, "container", open, assoc(role.role, target.Ref(), false, nil)), flags: flagsOf(target)}
	case "unsubscribe":
		sub := assoc("endpoint", ref(core.KindEndpoint, "e"), set, nil)
		return scenario{before: obj(k, "x", open, sub), after: obj(k, "x", open), flags: flagsOf(obj(core.KindEndpoint, "e", core.Flags{AdminConnect: true}))}
	case "relate-edit":
		b, a := relateEdit(k, set)
		return scenario{before: obj(k, "x", open, b), after: obj(k, "x", open, a), flags: flagsOf(
			obj(core.KindModel, "m1", open), obj(core.KindModel, "m2", open),
			obj(core.KindCredential, "c1", open), obj(core.KindCredential, "c2", open))}
	case "reorder": // locked entries included (FR-195); governed by the Worker's adminEdit
		p1 := assoc("promptChain[0]", ref(core.KindPrompt, "p1"), true, nil)
		p2 := assoc("promptChain[1]", ref(core.KindPrompt, "p2"), true, nil)
		q1, q2 := p2, p1
		q1.Role, q2.Role = "promptChain[0]", "promptChain[1]"
		return scenario{before: obj(k, "x", gov, p1, p2), after: obj(k, "x", gov, q1, q2), flags: flagsOf()}
	case "set-secret-ref": // replace a Credential reference by a Secret (docs/00 §33)
		b := assoc(slotRole[k], ref(core.KindCredential, "c1"), false, nil)
		return scenario{before: obj(k, "x", gov, b), after: obj(k, "x", gov, secretRefSlot(k, "adc-gitops-token/token")),
			flags: flagsOf(obj(core.KindCredential, "c1", open))}
	case "keep-secret-ref": // another field changes, the secretRef stays
		a := obj(k, "x", gov, secretRefSlot(k, "s/v"))
		a.Content = "changed"
		return scenario{before: obj(k, "x", gov, secretRefSlot(k, "s/v")), after: a, flags: flagsOf()}
	case "display-value":
		return scenario{action: authz.ActionDisplayValue, obj: obj(k, "x", gov)}
	case "set-value":
		return scenario{action: authz.ActionWriteValue, obj: obj(k, "x", gov)}
	}
	t.Fatalf("row %s/%s: unknown action", r.Kind, r.Action)
	return scenario{}
}

func (s scenario) run(pe authz.PolicyEngine, p core.Principal) authz.Decision {
	if s.obj != nil {
		return pe.AuthorizeAction(p, s.action, s.obj)
	}
	return pe.AuthorizeChange(p, s.before, s.after, s.flags)
}

// allowedActionsAgree checks IT-PE-06 for the rows that have an affordance.
func allowedActionsAgree(t *testing.T, pe authz.PolicyEngine, p core.Principal, r matrixRow, s scenario, d authz.Decision, cell string) {
	t.Helper()
	subject := s.obj
	if subject == nil && s.before != nil {
		subject = s.before
	}
	if subject == nil {
		return
	}
	aa := pe.AllowedActions(p, subject, s.flags)
	var got bool
	switch r.Action {
	case "update", "enable-disable", "keep-secret-ref":
		got = aa.Update
	case "delete":
		got = aa.Delete
	case "change-flags":
		got = aa.ChangeFlags
	case "reorder":
		got = aa.ChangeContainedLists
	case "display-value":
		got = aa.DisplayValue
	case "set-value":
		got = aa.WriteValue
	default:
		return
	}
	if got != d.Allowed {
		t.Errorf("%s: AllowedActions says %v, the decision %v (IT-PE-06)", cell, got, d.Allowed)
	}
}

// TestPermissionMatrix runs every row of docs/02 §5 (matrix.yaml) for admin
// and user, with the shipped and the flipped defaults (IT-PE-29): create
// cells follow the configured default, all other cells are the same.
func TestPermissionMatrix(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("testdata", "policy", "matrix.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Rows []matrixRow `json:"rows"`
	}
	if err := yaml.UnmarshalStrict(b, &m); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, r := range m.Rows {
		key := string(r.Kind) + "/" + r.Action
		if seen[key] {
			t.Errorf("row %s twice", key)
		}
		seen[key] = true
	}
	for _, k := range []core.Kind{core.KindWorker, core.KindPrompt, core.KindModel, core.KindConnection, core.KindGitRepository, core.KindCredential, core.KindEndpoint} {
		for _, a := range []string{"create", "read", "delete", "connect", "relate-edit", "change-flags"} {
			if !seen[string(k)+"/"+a] {
				t.Errorf("matrix.yaml lacks the row %s/%s", k, a)
			}
		}
	}

	results := map[string]map[string]authz.Decision{} // defaults file -> cell -> decision
	for _, file := range []string{"shipped.yaml", "flipped.yaml"} {
		d := loadKindDefaults(t, file)
		pe := newEngine(t, d)
		results[file] = map[string]authz.Decision{}
		for _, r := range m.Rows {
			switch {
			case r.Action == "read" || r.Action == "view-urls":
				// Not a PolicyEngine decision: read access is unconditional.
				if r.Admin != "Y" || r.Unset != "Y" || r.Set != "Y" {
					t.Errorf("%s/%s: want Y Y Y", r.Kind, r.Action)
				}
				continue
			case r.Admin == "-":
				if r.Unset != "-" || r.Set != "-" {
					t.Errorf("%s/%s: a not-applicable row must be - - -", r.Kind, r.Action)
				}
				continue
			}
			type cell struct {
				name   string
				p      core.Principal
				set    bool
				expect string
			}
			cells := []cell{
				{"admin", matrixAdmin, false, r.Admin}, {"admin, flag set", matrixAdmin, true, r.Admin},
				{"user, flag unset", matrixUser, false, r.Unset}, {"user, flag set", matrixUser, true, r.Set},
				{"admin acting as user, flag unset", matrixActing, false, r.Unset}, {"admin acting as user, flag set", matrixActing, true, r.Set},
			}
			if r.Action == "create" {
				// One cell per principal: the configured default decides.
				col := r.Unset
				if d[r.Kind].Permissions.AdminEdit {
					col = r.Set
				}
				cells = []cell{{"admin", matrixAdmin, false, r.Admin}, {"user", matrixUser, false, col}, {"admin acting as user", matrixActing, false, col}}
			}
			for _, c := range cells {
				name := fmt.Sprintf("%s: %s/%s, %s", file, r.Kind, r.Action, c.name)
				s := build(t, r, c.set, d)
				dec := s.run(pe, c.p)
				results[file][name[len(file)+2:]] = dec
				switch c.expect {
				case "Y":
					if !dec.Allowed || len(dec.Reasons) != 0 {
						t.Errorf("%s: got %v, want allowed", name, dec.Reasons)
					}
				case "N":
					found := false
					for _, rr := range dec.Reasons {
						found = found || string(rr.Code) == r.Deny
					}
					if dec.Allowed || !found {
						t.Errorf("%s: got allowed=%v %v, want denied with %s", name, dec.Allowed, dec.Reasons, r.Deny)
					}
				default:
					t.Errorf("%s: cell value %q", name, c.expect)
				}
				allowedActionsAgree(t, pe, c.p, r, s, dec, name)
			}
		}
	}
	// docs/00 §28, FR-241: the admin acting as user gets exactly the user's
	// decision (reasons included) in every cell.
	for file, cells := range results {
		for cell, dec := range cells {
			if !strings.Contains(cell, ", admin acting as user") {
				continue
			}
			want := cells[strings.Replace(cell, ", admin acting as user", ", user", 1)]
			if !reflect.DeepEqual(dec, want) {
				t.Errorf("%s: %s: acting admin %+v, user %+v", file, cell, dec, want)
			}
		}
	}
	// IT-PE-29: every non-create cell is identical under both defaults.
	for cell, dec := range results["shipped.yaml"] {
		if strings.Contains(cell, "/create,") {
			continue
		}
		if !reflect.DeepEqual(dec, results["flipped.yaml"][cell]) {
			t.Errorf("%s differs between shipped and flipped defaults", cell)
		}
	}
	// The flipped defaults flip admin-only creation for every kind (IT-PE-27).
	shipped, flipped := loadKindDefaults(t, "shipped.yaml"), loadKindDefaults(t, "flipped.yaml")
	for k := range shipped {
		if shipped.AdminOnlyCreate(k) == flipped.AdminOnlyCreate(k) {
			t.Errorf("AdminOnlyCreate(%s) is the same in shipped and flipped", k)
		}
	}
}
