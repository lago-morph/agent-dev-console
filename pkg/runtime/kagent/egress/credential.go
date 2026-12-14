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
	// basic: the value goes into header (the temporary header
	// X-ADC-Git-Token) and a backend-phase transformation builds
	// Authorization: Basic base64(<username>:<value>) (G1 SP-39).
	basic    bool
	username string
}

// GitTokenHeader is the temporary header of the Basic scheme (docs/06 §3.5).
const GitTokenHeader = "X-ADC-Git-Token"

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

// gitCredential translates a GitRepository's auth with its resolved Secret
// (docs/06 §3.5): bearer as Authorization "Bearer ", header as <headerName>
// with the format prefix (absent format = "{{value}}"), basic through the
// temporary header and the Basic transformation. nil without auth.
func gitCredential(gr *v1alpha1.GitRepository, ref *runtime.SecretKeyRef) (*credential, error) {
	a := gr.Spec.Auth
	switch {
	case a == nil && ref == nil:
		return nil, nil
	case a == nil || ref == nil:
		return nil, fmt.Errorf("egress: GitRepository %q: auth and resolved Secret must be set together", gr.Name)
	}
	switch a.Scheme {
	case "bearer":
		return &credential{secret: *ref, header: "Authorization", prefix: "Bearer "}, nil
	case "header":
		format := a.Format
		if format == "" {
			format = valuePlaceholder
		}
		prefix, err := formatPrefix(format)
		if err != nil {
			return nil, fmt.Errorf("egress: GitRepository %q auth: %w", gr.Name, err)
		}
		return &credential{secret: *ref, header: a.HeaderName, prefix: prefix}, nil
	case "basic":
		if a.Username == "" || strings.Contains(a.Username, ":") {
			return nil, fmt.Errorf("egress: GitRepository %q auth: basic needs a username without ':'", gr.Name)
		}
		return &credential{secret: *ref, header: GitTokenHeader, basic: true, username: a.Username}, nil
	}
	return nil, &errs.UnsupportedError{Feature: "GitRepository auth scheme " + a.Scheme}
}

// basicExpression is the CEL expression of the Basic transformation
// (docs/06 §3.5, §9.2). The username enters as a CEL string literal with
// '\' and '"' escaped (the cheaper of the two options of docs/06 §3.5;
// docs/owner-review/2026-12-14-orch/adc-mk9.md item 6).
func basicExpression(username string) string {
	lit := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(username)
	return `"Basic " + base64.encode(bytes("` + lit + `:" + request.headers["` + strings.ToLower(GitTokenHeader) + `"]))`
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
	backend := map[string]any{"auth": map[string]any{
		"secretRef": map[string]any{"name": cr.secret.Name, "key": cr.secret.Key},
		"location":  map[string]any{"header": header},
	}}
	if cr.basic {
		// Backend phase only: a traffic-phase transformation runs before
		// backend.auth and would leak the token (G1 SP-39).
		backend["transformation"] = map[string]any{"request": map[string]any{
			"set":    []any{map[string]any{"name": "Authorization", "value": basicExpression(cr.username)}},
			"remove": []any{GitTokenHeader},
		}}
	}
	u.Object["spec"] = map[string]any{
		"targetRefs": routeTarget(name),
		"backend":    backend,
	}
	return u
}
