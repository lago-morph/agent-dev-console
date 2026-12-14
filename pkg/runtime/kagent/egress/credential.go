package egress

import (
	"fmt"
	"strings"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
	"github.com/lago-morph/agent-dev-console/pkg/runtime"
	"github.com/lago-morph/agent-dev-console/pkg/runtime/kagent/kobj"
)

// valuePlaceholder ends every credential format (docs/05 §3.3, §3.4).
const valuePlaceholder = "{{value}}"

// credential is how the one credential of a Connection or GitRepository is
// injected on every request (docs/06 §3.4 row "credential", §3.5): the
// Secret and key it is read from and the header it is sent in.
type credential struct {
	secret runtime.SecretKeyRef
	header string // header name
	prefix string // literal text before the value; "" = none
}

// connectionCredential translates a Connection's credential binding with its
// resolved Secret; nil when the Connection has none. The binding and the
// resolved Secret come together (a route without its credential policy
// would send no credential, IT-RA-08).
func connectionCredential(c *v1alpha1.Connection, ref *runtime.SecretKeyRef) (*credential, error) {
	b := c.Spec.Credential
	switch {
	case b == nil && ref == nil:
		return nil, nil
	case b == nil || ref == nil:
		return nil, fmt.Errorf("egress: Connection %q: credential binding and resolved Secret must be set together", c.Name)
	}
	if b.In != "header" {
		// in: query is bead adc-mk9.5 (docs/09 A-56).
		return nil, &errs.UnsupportedError{Feature: "Connection credential in: " + b.In}
	}
	prefix, err := formatPrefix(b.Format)
	if err != nil {
		return nil, fmt.Errorf("egress: Connection %q credential: %w", c.Name, err)
	}
	return &credential{secret: *ref, header: b.Name, prefix: prefix}, nil
}

// formatPrefix is the literal text of a format before its one trailing
// {{value}} (docs/06 §3.4: prefix = format text before {{value}}).
func formatPrefix(format string) (string, error) {
	p, ok := strings.CutSuffix(format, valuePlaceholder)
	if !ok || strings.Contains(p, valuePlaceholder) {
		return "", fmt.Errorf("format %q must end with the only %s", format, valuePlaceholder)
	}
	return p, nil
}

// credentialPolicy is AgentgatewayPolicy <c>-<o>-cred on the whole route
// <c>-<o> (no sectionName): backend.auth with secretRef {name, key} - the
// key always written (G1 SP-01) - and the header location.
func (g *Generator) credentialPolicy(owner kobj.Owner, name string, cr *credential) *unstructured.Unstructured {
	header := map[string]any{"name": cr.header}
	if cr.prefix != "" {
		header["prefix"] = cr.prefix
	}
	u := kobj.New(AgentgatewayAPIVersion, "AgentgatewayPolicy", g.cfg.ConsoleNamespace, name+"-cred", owner)
	u.Object["spec"] = map[string]any{
		"targetRefs": routeTarget(name),
		"backend": map[string]any{"auth": map[string]any{
			"secretRef": map[string]any{"name": cr.secret.Name, "key": cr.secret.Key},
			"location":  map[string]any{"header": header},
		}},
	}
	return u
}
