package authz

import (
	"fmt"
	"maps"
	"reflect"
	"sort"
	"strings"

	"github.com/lago-morph/agent-dev-console/pkg/core"
)

// consoleKinds are the kinds NewPolicyEngine requires a configured default
// for (docs/05 §1.1). The decision code never compares a kind with a
// constant (docs/04 §4.2.2, ADR-011; IT-PE-31): everything kind-specific
// comes from the configured KindDefaults.
var consoleKinds = []core.Kind{
	core.KindWorker, core.KindPrompt, core.KindModel, core.KindConnection,
	core.KindGitRepository, core.KindCredential, core.KindEndpoint,
}

// helmKey is the Helm values key of the default of kind k (docs/04 §9.1:
// defaults.worker, ..., defaults.gitrepository).
func helmKey(k core.Kind) string { return "defaults." + strings.ToLower(string(k)) }

// NewPolicyEngine returns the PolicyEngine for the configured per-kind
// defaults (docs/04 §4.2.2, ADR-011). It fails, naming the Helm key, if d
// lacks a console kind (FR-144: the console refuses to start).
func NewPolicyEngine(d KindDefaults) (PolicyEngine, error) {
	var missing []string
	for _, k := range consoleKinds {
		if _, ok := d[k]; !ok {
			missing = append(missing, helmKey(k))
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("authz: missing per-kind default(s) %s in the Helm values", strings.Join(missing, ", "))
	}
	return &engine{defaults: maps.Clone(d)}, nil
}

// engine implements PolicyEngine. It holds only the configured defaults and
// is immutable after construction, hence goroutine-safe.
type engine struct {
	defaults KindDefaults
}

var _ PolicyEngine = (*engine)(nil)

// AuthorizeChange implements PolicyEngine (docs/04 §4.2.2 decision
// algorithm, steps 1-5; step 6 is withdrawn).
func (e *engine) AuthorizeChange(p core.Principal, before, after core.Object, flags TargetFlags) Decision {
	// Preconditions (fail-safe deny for every role, IT-PE-01).
	if isNil(before) && isNil(after) {
		return Decision{}
	}
	if !isNil(before) && !isNil(after) && before.Ref() != after.Ref() {
		return Decision{}
	}
	if p.Role == core.RoleAdmin {
		return Decision{Allowed: true} // FR-003
	}

	var reasons []DenialReason
	switch {
	case isNil(before): // create
		reasons = e.create(after, flags)
	case isNil(after): // delete: the object's own adminEdit only (step 2; step 6 withdrawn)
		if before.Flags().AdminEdit {
			reasons = append(reasons, DenialReason{Code: ReasonAdminEdit, Resource: before.Ref()})
		}
	default:
		reasons = update(before, after, flags)
	}
	return decide(reasons)
}

// create is step 1 plus step 5 for a new object: every association of a
// new object is an add.
func (e *engine) create(after core.Object, flags TargetFlags) []DenialReason {
	var reasons []DenialReason
	ref := after.Ref()
	if e.defaults.AdminOnlyCreate(ref.Kind) {
		reasons = append(reasons, DenialReason{Code: ReasonAdminOnlyKind, Resource: ref}) // FR-012, DM-INV-07
	}
	if after.Flags() != e.defaults[ref.Kind].Permissions {
		reasons = append(reasons, DenialReason{Code: ReasonFlagsAdminOnly, Resource: ref}) // FR-010, FR-011, DM-INV-10
	}
	assocs := after.Associations()
	for i := range assocs {
		if assocs[i].AdminRelate { // FR-194: a new association starts unlocked
			reasons = append(reasons, assocReason(ReasonFlagsAdminOnly, ref, assocs[i]))
		}
	}
	reasons = append(reasons, secretRefReasons(ref, nil, assocs)...)
	return append(reasons, connectReasons(nil, assocs, flags)...)
}

// update is steps 2, 4 and 5 for a change of an existing object.
func update(before, after core.Object, flags TargetFlags) []DenialReason {
	var reasons []DenialReason
	ref := after.Ref()
	// Step 2: the object itself.
	if before.Flags().AdminEdit {
		reasons = append(reasons, DenialReason{Code: ReasonAdminEdit, Resource: ref}) // FR-014, DM-INV-08
	}
	if after.Flags() != before.Flags() {
		reasons = append(reasons, DenialReason{Code: ReasonFlagsAdminOnly, Resource: ref}) // FR-010
	}
	beforeAssocs, afterAssocs := before.Associations(), after.Associations()
	lockedBefore, lockedAfter := locked(beforeAssocs), locked(afterAssocs)
	// Step 4: every locked association of before must survive unchanged and
	// still locked; chain items may move (FR-017, FR-018, FR-020, FR-193,
	// FR-195, DM-INV-12).
	lost := unmatched(lockedBefore, lockedAfter)
	for _, a := range lost {
		reasons = append(reasons, assocReason(ReasonAdminRelate, ref, a))
	}
	// Step 2 (r8): only an admin sets or clears Admin relate (FR-194). A
	// locked association of after that matches no locked association of
	// before was locked by the user, unless it stands in the place (same
	// role) of a lost locked one: that is an edit of a locked relationship,
	// already reported by step 4 (IT-PE-07 i, IT-PE-11 a). A lost locked
	// association that stays in its place (same role, target and attrs) but
	// unlocked was unlocked by the user (IT-PE-07 k); a duplicate elsewhere
	// in the chain does not count (IT-PE-07 h).
	lostRoles := map[string]bool{}
	for _, a := range lost {
		lostRoles[a.Role] = true
	}
	for _, a := range unmatched(lockedAfter, lockedBefore) {
		if !lostRoles[a.Role] {
			reasons = append(reasons, assocReason(ReasonFlagsAdminOnly, ref, a))
		}
	}
	for _, a := range lost {
		for _, b := range afterAssocs {
			if b.Role == a.Role && !b.AdminRelate && sameRelation(a, b) {
				reasons = append(reasons, assocReason(ReasonFlagsAdminOnly, ref, a))
				break
			}
		}
	}
	// docs/00 §33: only an admin sets, changes or removes a secretRef.
	reasons = append(reasons, secretRefReasons(ref, beforeAssocs, afterAssocs)...)
	// Step 5: adminConnect of each added contained object.
	return append(reasons, connectReasons(beforeAssocs, afterAssocs, flags)...)
}

// secretRefReasons is the secretRef rule of docs/00 §33 (FR-048, FR-023):
// a user may not add, change or remove a secretRef in any credential slot.
// The secretRef slots of before and after are matched as a multiset by
// (role class, secretRef), like the Admin relate locks of step 4: an
// unchanged secretRef does not block the user's other edits, and the origin
// carrying it may be renamed. Each unmatched slot of after (added or changed)
// and of before (removed or changed) is one reason naming the containing
// object and the slot.
func secretRefReasons(ref core.ObjectRef, before, after []core.Association) []DenialReason {
	b, a := secretRefs(before), secretRefs(after)
	var reasons []DenialReason
	for _, s := range append(unmatchedSecretRefs(a, b), unmatchedSecretRefs(b, a)...) {
		reasons = append(reasons, assocReason(ReasonSecretRefAdminOnly, ref, s))
	}
	return reasons
}

// secretRefs returns the secretRef credential slots of assocs (no target,
// Attrs["secretRef"] set).
func secretRefs(assocs []core.Association) []core.Association {
	var out []core.Association
	for _, a := range assocs {
		if _, ok := a.Attrs["secretRef"]; ok && a.Target == (core.ObjectRef{}) {
			out = append(out, a)
		}
	}
	return out
}

// unmatchedSecretRefs returns the slots of want that find no distinct slot
// of have with the same role class and secretRef.
func unmatchedSecretRefs(want, have []core.Association) []core.Association {
	used := make([]bool, len(have))
	var out []core.Association
next:
	for _, w := range want {
		for i, h := range have {
			if !used[i] && roleClass(w.Role) == roleClass(h.Role) && w.Attrs["secretRef"] == h.Attrs["secretRef"] {
				used[i] = true
				continue next
			}
		}
		out = append(out, w)
	}
	return out
}

// connectReasons is step 5 (FR-015, FR-177, FR-184, DM-INV-11): for each
// association of after whose (role class, target) is not in before (a
// changed target is an add of the new target; moving a chain item is not an
// add), the contained object's adminConnect denies. Flags that cannot be
// resolved count as set. Associations without a target (inline chain text,
// secretRef slots) name no console object and are not checked.
func connectReasons(before, after []core.Association, flags TargetFlags) []DenialReason {
	type key struct {
		class  string
		target core.ObjectRef
	}
	have := map[key]int{}
	for _, a := range before {
		have[key{roleClass(a.Role), a.Target}]++
	}
	var reasons []DenialReason
	for _, a := range after {
		if a.Target == (core.ObjectRef{}) {
			continue
		}
		k := key{roleClass(a.Role), a.Target}
		if have[k] > 0 {
			have[k]--
			continue
		}
		if f, ok := resolve(flags, a.Target); !ok || f.AdminConnect {
			reasons = append(reasons, assocReason(ReasonAdminConnect, a.Target, a))
		}
	}
	return reasons
}

func resolve(flags TargetFlags, ref core.ObjectRef) (core.Flags, bool) {
	if flags == nil {
		return core.Flags{}, false
	}
	return flags(ref)
}

// AuthorizeAction implements PolicyEngine: displayValue and writeValue are
// allowed to exactly those permitted to set the value (FR-016, DM-INV-08,
// DM-INV-09). Any other action is denied (fail-safe; invoke is withdrawn).
func (e *engine) AuthorizeAction(p core.Principal, a Action, obj core.Object) Decision {
	if isNil(obj) || (a != ActionDisplayValue && a != ActionWriteValue) {
		return Decision{}
	}
	if p.Role == core.RoleAdmin {
		return Decision{Allowed: true}
	}
	if obj.Flags().AdminEdit {
		return decide([]DenialReason{{Code: ReasonCredentialValue, Resource: obj.Ref()}})
	}
	return Decision{Allowed: true}
}

// AllowedActions implements PolicyEngine, consistent with AuthorizeChange
// and AuthorizeAction.
func (e *engine) AllowedActions(p core.Principal, obj core.Object, _ TargetFlags) AllowedActions {
	if isNil(obj) {
		return AllowedActions{}
	}
	if p.Role == core.RoleAdmin {
		return AllowedActions{
			Update: true, Delete: true, ChangeFlags: true, DisplayValue: true, WriteValue: true,
			ChangeContainedLists: true, EditRelateFlags: true,
		}
	}
	editable := !obj.Flags().AdminEdit
	return AllowedActions{
		Update:                editable,
		Delete:                editable,
		DisplayValue:          e.AuthorizeAction(p, ActionDisplayValue, obj).Allowed,
		WriteValue:            e.AuthorizeAction(p, ActionWriteValue, obj).Allowed,
		ChangeContainedLists:  editable,
		ProtectedAssociations: locked(obj.Associations()),
	}
}

// roleClass is the role without a chain index: "promptChain[3]" ->
// "promptChain". Chain items (AS-1 and AS-2) form one class, matched
// regardless of position (FR-195); every other role is its own class.
func roleClass(role string) string {
	if i := strings.IndexByte(role, '['); i >= 0 && strings.HasSuffix(role, "]") {
		return role[:i]
	}
	return role
}

// sameRelation reports whether a and b are the same relationship in the
// sense of step 4: same role class, target and attrs.
func sameRelation(a, b core.Association) bool {
	return roleClass(a.Role) == roleClass(b.Role) && a.Target == b.Target && maps.Equal(a.Attrs, b.Attrs)
}

// locked returns the associations with AdminRelate set.
func locked(assocs []core.Association) []core.Association {
	var out []core.Association
	for _, a := range assocs {
		if a.AdminRelate {
			out = append(out, a)
		}
	}
	return out
}

// unmatched returns the associations of want that find no distinct match in
// have (multiset matching with sameRelation).
func unmatched(want, have []core.Association) []core.Association {
	used := make([]bool, len(have))
	var out []core.Association
next:
	for _, w := range want {
		for i, h := range have {
			if !used[i] && sameRelation(w, h) {
				used[i] = true
				continue next
			}
		}
		out = append(out, w)
	}
	return out
}

func assocReason(code ReasonCode, resource core.ObjectRef, a core.Association) DenialReason {
	a.Attrs = maps.Clone(a.Attrs)
	return DenialReason{Code: code, Resource: resource, Association: &a}
}

// decide turns the collected violations into a Decision, the reasons sorted
// by code, resource kind and name, then association role (R0 decision, bead
// adc-mee item 20f).
func decide(reasons []DenialReason) Decision {
	if len(reasons) == 0 {
		return Decision{Allowed: true}
	}
	sort.SliceStable(reasons, func(i, j int) bool {
		a, b := reasons[i], reasons[j]
		if a.Code != b.Code {
			return a.Code < b.Code
		}
		if a.Resource.Kind != b.Resource.Kind {
			return a.Resource.Kind < b.Resource.Kind
		}
		if a.Resource.Name != b.Resource.Name {
			return a.Resource.Name < b.Resource.Name
		}
		return role(a) < role(b)
	})
	return Decision{Reasons: reasons}
}

func role(r DenialReason) string {
	if r.Association == nil {
		return ""
	}
	return r.Association.Role
}

// isNil reports whether o is nil, also when it is a typed nil pointer in a
// non-nil interface.
func isNil(o core.Object) bool {
	if o == nil {
		return true
	}
	v := reflect.ValueOf(o)
	return v.Kind() == reflect.Pointer && v.IsNil()
}
