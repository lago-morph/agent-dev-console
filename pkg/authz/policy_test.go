package authz

import (
	"testing"

	"github.com/lago-morph/agent-dev-console/pkg/core"
)

func TestKindDefaultsAdminOnlyCreate(t *testing.T) {
	d := KindDefaults{
		core.KindModel:  {Permissions: core.Flags{AdminEdit: true}},
		core.KindWorker: {Permissions: core.Flags{AdminConnect: true}},
	}
	for kind, want := range map[core.Kind]bool{
		core.KindModel:    true,  // configured default has adminEdit
		core.KindWorker:   false, // adminConnect alone does not make a kind admin-only
		core.KindEndpoint: true,  // not configured: fail-safe
	} {
		if got := d.AdminOnlyCreate(kind); got != want {
			t.Errorf("AdminOnlyCreate(%s) = %v, want %v", kind, got, want)
		}
	}
}
