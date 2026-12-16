package authz

import (
	"encoding/json"

	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
)

// Action is a non-structural action on an existing object, decided by
// PolicyEngine.AuthorizeAction, or one of the structural actions that
// AuthorizeChange decides.
type Action string

// The actions of docs/04 §4.2.2.
const (
	ActionCreate       Action = "create"
	ActionUpdate       Action = "update"
	ActionDelete       Action = "delete"
	ActionChangeFlags  Action = "changeFlags"
	ActionDisplayValue Action = "displayValue" // display a Credential value (docs/00 §19.2)
	ActionWriteValue   Action = "writeValue"   // set a typed or generated Credential value
)

// ReasonCode is the reason of one denial. It is an alias of errs.ReasonCode
// so that package errs (ForbiddenError) does not import this package.
type ReasonCode = errs.ReasonCode

// The reason codes of docs/04 §4.2.2 (problem field violations[].reason,
// docs/04 §4.3.3).
const (
	ReasonAdminEdit       ReasonCode = "adminEdit"
	ReasonAdminConnect    ReasonCode = "adminConnect"
	ReasonAdminRelate     ReasonCode = "adminRelate"
	ReasonAdminOnlyKind   ReasonCode = "adminOnlyKind"
	ReasonFlagsAdminOnly  ReasonCode = "flagsAdminOnly"
	ReasonCredentialValue ReasonCode = "credentialValue"
	// ReasonSecretRefAdminOnly: a user added, changed or removed a secretRef
	// credential slot (docs/00 §33); the reason names the containing object
	// and the slot.
	ReasonSecretRefAdminOnly ReasonCode = "secretRefAdminOnly"
)

// DenialReason is one violation: Code, the Resource carrying the flag (for
// adminRelate: the containing object holding the relationship) and, for
// adminConnect / adminRelate / flagsAdminOnly on an association, the
// Association. It is an alias of errs.DenialReason (see ReasonCode).
type DenialReason = errs.DenialReason

// Decision is the result of a policy evaluation.
type Decision struct {
	Allowed bool
	// Reasons holds all violations, not only the first (the UI shows all),
	// sorted by code (byte order of the code string), then resource kind and
	// name, then association role (provisional R0 decision, bead adc-mee).
	Reasons []DenialReason
}

// TargetFlags resolves the flags of contained objects from the same snapshot
// as the objects under decision. Flags that cannot be resolved are treated as
// all set (fail-safe).
type TargetFlags func(core.ObjectRef) (core.Flags, bool)

// KindDefault is the configured default of one console kind (Helm
// defaults.<kind>, docs/05 §2.2.1, ADR-011). Permissions is what users must
// create with (DM-INV-10) and what the create form preselects (UI-3). Other
// carries the kind's other create-time defaults as a JSON fragment of the
// kind's spec schema (e.g. endpoint internal / external), validated at
// start-up and applied by the API's default step (docs/04 §3.2), not by the
// PolicyEngine.
type KindDefault struct {
	Permissions core.Flags
	Other       json.RawMessage
}

// KindDefaults holds one entry per console kind; a kind missing from the Helm
// values gets the chart's shipped default (docs/05 §2.2.1: adminEdit true for
// Model, Connection, GitRepository, Credential, Endpoint; false for Worker,
// Prompt; adminConnect false everywhere). There is no adminRelate default: a
// new association starts unlocked (docs/00 §20.1).
type KindDefaults map[core.Kind]KindDefault

// AdminOnlyCreate reports whether only admins may create objects of kind k
// (FR-012, DM-INV-07): true iff the configured default has adminEdit set.
// Fail-safe: an unknown kind is admin-only. No kind is hard-coded.
func (d KindDefaults) AdminOnlyCreate(k core.Kind) bool {
	kd, ok := d[k]
	return !ok || kd.Permissions.AdminEdit
}

// PolicyEngine is the single source of truth for the permission rules
// (FR-010…FR-023, FR-177, FR-184, FR-193…FR-195, DM-INV-07…13 and the docs/02
// §5 matrix); the decision algorithm is docs/04 §4.2.2. Its methods are pure
// functions: no I/O, goroutine-safe, deterministic, no errors; all inputs,
// including the flags of contained objects, are passed in by the caller from
// one snapshot. An admin is always allowed (FR-003). Calls arriving at
// Endpoints are never authorised by the PolicyEngine.
//
// The engine is constructed with the configured KindDefaults and derives
// admin-only creation from them. The constructor (docs/04 §4.2.2:
// NewPolicyEngine(d KindDefaults) (PolicyEngine, error), a start-up error
// naming the Helm key if d lacks a kind, FR-144) belongs to the
// implementation.
type PolicyEngine interface {
	// AuthorizeChange decides create (before == nil), update and delete
	// (after == nil). It applies FR-010…FR-020, FR-177 and FR-184 in one
	// evaluation. before, after and flags come from the same snapshot; at
	// least one of before / after is non-nil; both have the same Ref if both
	// are set. A violated precondition yields Allowed=false (fail-safe deny),
	// never a panic.
	AuthorizeChange(p core.Principal, before, after core.Object, flags TargetFlags) Decision
	// AuthorizeAction decides the non-structural actions on an existing,
	// non-nil object (displayValue, writeValue).
	AuthorizeAction(p core.Principal, a Action, obj core.Object) Decision
	// AllowedActions returns the UI affordances for obj, consistent with the
	// two methods above.
	AllowedActions(p core.Principal, obj core.Object, flags TargetFlags) AllowedActions
}

// AllowedActions are the UI affordances of one object for one Principal.
type AllowedActions struct {
	Update, Delete, ChangeFlags, DisplayValue, WriteValue bool
	// ChangeContainedLists is false only if the Principal may not update the
	// object (adminEdit); it covers adding and reordering.
	ChangeContainedLists bool
	// ProtectedAssociations are the associations with AdminRelate set, for a
	// user (UI-6, UI-37); they stay movable in the chain (UI-36).
	ProtectedAssociations []core.Association
	// EditRelateFlags: the Principal may tick / clear Admin relate on
	// associations (admin only, FR-194).
	EditRelateFlags bool
}
