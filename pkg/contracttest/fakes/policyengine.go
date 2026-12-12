package fakes

import (
	"github.com/lago-morph/agent-dev-console/pkg/authz"
	"github.com/lago-morph/agent-dev-console/pkg/core"
)

// PermissivePolicyEngine is a stub, not a fake: it allows everything, for
// every role. It stands in until the real PolicyEngine (C3) lands and must
// not be used to test a permission rule. Like the real engine it denies a
// change whose preconditions are violated (docs/04 §4.2.2: both objects nil,
// or different Refs).
type PermissivePolicyEngine struct{}

var _ authz.PolicyEngine = PermissivePolicyEngine{}

// AuthorizeChange implements authz.PolicyEngine.
func (PermissivePolicyEngine) AuthorizeChange(_ core.Principal, before, after core.Object, _ authz.TargetFlags) authz.Decision {
	if before == nil && after == nil {
		return authz.Decision{}
	}
	if before != nil && after != nil && before.Ref() != after.Ref() {
		return authz.Decision{}
	}
	return authz.Decision{Allowed: true}
}

// AuthorizeAction implements authz.PolicyEngine.
func (PermissivePolicyEngine) AuthorizeAction(core.Principal, authz.Action, core.Object) authz.Decision {
	return authz.Decision{Allowed: true}
}

// AllowedActions implements authz.PolicyEngine.
func (PermissivePolicyEngine) AllowedActions(core.Principal, core.Object, authz.TargetFlags) authz.AllowedActions {
	return authz.AllowedActions{
		Update: true, Delete: true, ChangeFlags: true, DisplayValue: true, WriteValue: true,
		ChangeContainedLists: true, EditRelateFlags: true,
	}
}
