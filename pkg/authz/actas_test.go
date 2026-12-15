package authz_test

import (
	"testing"

	"github.com/lago-morph/agent-dev-console/pkg/authz"
	"github.com/lago-morph/agent-dev-console/pkg/core"
)

// TestActAsUser: only an admin sending "user" is lowered to role user; the
// subject is kept and the header never raises a user (docs/00 §28, FR-241).
// The decisions of the acting admin across the permission matrix are in
// TestPermissionMatrix.
func TestActAsUser(t *testing.T) {
	admin := core.Principal{Subject: "alice", Issuer: "iss", Role: core.RoleAdmin}
	user := core.Principal{Subject: "bob", Issuer: "iss", Role: core.RoleUser}
	for _, c := range []struct {
		name   string
		p      core.Principal
		header string
		role   core.Role
		acting bool
	}{
		{"admin, no header", admin, "", core.RoleAdmin, false},
		{"admin, user", admin, "user", core.RoleUser, true},
		{"admin, User with spaces", admin, " User ", core.RoleUser, true},
		{"admin, admin", admin, "admin", core.RoleAdmin, false},
		{"admin, other value", admin, "nobody", core.RoleAdmin, false},
		{"user, user", user, "user", core.RoleUser, false},
		{"user, admin", user, "admin", core.RoleUser, false},
	} {
		got, acting := authz.ActAs(c.p, c.header)
		if got.Role != c.role || acting != c.acting {
			t.Errorf("%s: role %s acting %v, want %s %v", c.name, got.Role, acting, c.role, c.acting)
		}
		if got.Subject != c.p.Subject || got.Issuer != c.p.Issuer {
			t.Errorf("%s: identity changed to %s/%s", c.name, got.Issuer, got.Subject)
		}
	}
}
