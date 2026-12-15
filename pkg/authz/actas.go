package authz

import (
	"strings"

	"github.com/lago-morph/agent-dev-console/pkg/core"
)

// ActAsHeader is the request header with which an admin asks the console API
// to decide as for a user (docs/00 §29, FR-242).
const ActAsHeader = "X-ADC-Act-As"

// ActAs returns the Principal whose role every authorization decision of the
// request uses, given the value of ActAsHeader. An admin who sends "user"
// acts as a user: the result has role user and acting is true. The header can
// only lower the role: for a user, or any other value, p is returned
// unchanged. The subject stays the same (it is the same person).
func ActAs(p core.Principal, header string) (_ core.Principal, acting bool) {
	if p.Role != core.RoleAdmin || !strings.EqualFold(strings.TrimSpace(header), string(core.RoleUser)) {
		return p, false
	}
	p.Role = core.RoleUser
	return p, true
}
