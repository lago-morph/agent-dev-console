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

// credential is how the credential of a Connection origin or of a
// GitRepository is injected on every request to it (docs/06 §3.4 row
// "credential", §3.5): the Secret and key it is read from and the header it
// is sent in.
type credential struct {
	secret runtime.SecretKeyRef
	header string // header name
	prefix string // literal text before the value; "" = none
	// query: the value goes into this query parameter instead of a header
	// (in: query; G1 SP-19).
	query string
	// basic: the value goes into header (the temporary header
	// X-ADC-Git-Token) and a backend-phase transformation builds
	// Authorization: Basic base64(<username>:<value>) (G1 SP-39).
	basic    bool
	username string
}

// GitTokenHeader is the temporary header of the Basic scheme (docs/06 §3.5).
const GitTokenHeader = "X-ADC-Git-Token"

// connectionCredentials sets the credential of every origin of Connection c
// (docs/06 §3.4 row "credential"; docs/00 §31): each origin's own binding
// spec.egress.origins[o].credential with its resolved Secret
// d.OriginCredentials[o]; an origin without binding gets none. Until the
// cleanup bead adc-2l2.10 the legacy Connection-level spec.credential with
// d.Credential still applies, identically to every origin; a Connection
// may not use both shapes (decision log adc-2l2.1 item 6).
func connectionCredentials(c *v1alpha1.Connection, d runtime.ConnectionDesired, origins []origin) error {
	if c.Spec.Credential != nil || d.Credential != nil {
		for _, eo := range c.Spec.Egress.Origins {
			if eo.Credential != nil || d.OriginCredentials[eo.Name] != nil {
				return fmt.Errorf("egress: Connection %q: origin %q has a credential next to the Connection-level credential", c.Name, eo.Name)
			}
		}
		cr, err := bindingCredential(fmt.Sprintf("Connection %q", c.Name), c.Spec.Credential, d.Credential)
		if err != nil {
			return err
		}
		for i := range origins {
			origins[i].cred = cr
		}
		return nil
	}
	known := make(map[string]bool, len(origins))
	for i, eo := range c.Spec.Egress.Origins {
		known[eo.Name] = true
		cr, err := bindingCredential(fmt.Sprintf("Connection %q origin %q", c.Name, eo.Name), eo.Credential, d.OriginCredentials[eo.Name])
		if err != nil {
			return err
		}
		origins[i].cred = cr
	}
	for o := range d.OriginCredentials {
		if !known[o] {
			return fmt.Errorf("egress: Connection %q: resolved credential for unknown origin %q", c.Name, o)
		}
	}
	return nil
}

// bindingCredential translates one credential binding with its resolved
// Secret; nil when neither is set. The binding and the resolved Secret come
// together (a route without its credential policy would send no
// credential, IT-RA-08). subject names the owner in errors.
func bindingCredential(subject string, b *v1alpha1.CredentialBinding, ref *runtime.SecretKeyRef) (*credential, error) {
	switch {
	case b == nil && ref == nil:
		return nil, nil
	case b == nil || ref == nil:
		return nil, fmt.Errorf("egress: %s: credential binding and resolved Secret must be set together", subject)
	}
	switch b.In {
	case "header":
	case "query":
		// backend.auth.location.queryParameter has no prefix: only the
		// format "{{value}}" can be expressed (docs/06 §3.4, G1 SP-19).
		if b.Format != valuePlaceholder {
			return nil, &errs.UnsupportedError{Feature: "Connection credential in: query with format " + b.Format}
		}
		return &credential{secret: *ref, query: b.Name}, nil
	default:
		return nil, &errs.UnsupportedError{Feature: "Connection credential in: " + b.In}
	}
	prefix, err := formatPrefix(b.Format)
	if err != nil {
		return nil, fmt.Errorf("egress: %s credential: %w", subject, err)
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
// key always written (G1 SP-01) - and the header or query-parameter
// location.
func (g *Generator) credentialPolicy(owner kobj.Owner, name string, cr *credential) *unstructured.Unstructured {
	location := map[string]any{"queryParameter": map[string]any{"name": cr.query}}
	if cr.query == "" {
		header := map[string]any{"name": cr.header}
		if cr.prefix != "" {
			header["prefix"] = cr.prefix
		}
		location = map[string]any{"header": header}
	}
	u := kobj.New(AgentgatewayAPIVersion, "AgentgatewayPolicy", g.cfg.ConsoleNamespace, name+"-cred", owner)
	backend := map[string]any{"auth": map[string]any{
		"secretRef": map[string]any{"name": cr.secret.Name, "key": cr.secret.Key},
		"location":  location,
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
