package egress

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/runtime"
	"github.com/lago-morph/agent-dev-console/pkg/runtime/kagent/kobj"
)

// API versions of the generated egress objects (docs/06 §2.2, §3.4;
// agentgateway v1.8.1 and Gateway API v1.7.0, platform/versions.yaml).
const (
	AgentgatewayAPIVersion = "agentgateway.dev/v1alpha1"
	HTTPRouteAPIVersion    = "gateway.networking.k8s.io/v1"

	agentgatewayGroup = "agentgateway.dev"
	gatewayAPIGroup   = "gateway.networking.k8s.io"
)

// AllRuleName names the one route rule of an origin without rules (docs/06
// §3.4: default allow).
const AllRuleName = "all"

// origin is one egress origin of a Connection (or the derived origin of a
// GitRepository), parsed.
type origin struct {
	name string // <o>
	host string
	port int64
	// rules are the route rules; empty = one rule "all" (default allow).
	rules []routeRule
}

// routeRule is one HTTPRoute rule: one PathPrefix match below the origin
// with one method (docs/06 §3.4, G1 SP-39).
type routeRule struct {
	name   string // <r-id>-<method>
	method string
	path   string // the console path prefix, "/..."
}

// Connection returns the egress objects of one Connection or GitRepository
// (runtime.RuntimeAdapter.GenerateConnection; docs/04 §3.7 ConnectionSync,
// docs/06 §3.4, §3.5): per origin <o> the AgentgatewayBackend, HTTPRoute,
// access policy and credential policy (if any) of <c>-<o>, then the ExternalSecret adc-gwkeys-<c>. The
// route and its access policy are always generated together (a route
// without its access policy is open, docs/09 A-54).
func (g *Generator) Connection(d runtime.ConnectionDesired) ([]core.Manifest, error) {
	switch {
	case d.Connection != nil && d.GitRepository == nil:
		c := d.Connection
		cr, err := connectionCredential(c, d.Credential)
		if err != nil {
			return nil, err
		}
		origins, err := connectionOrigins(c.Name, c.Spec.Egress.Origins)
		if err != nil {
			return nil, err
		}
		return g.egressObjects(kobj.Owner{Kind: core.KindConnection, Name: c.Name}, c.Name, origins, cr, d.RuntimeAgents)
	case d.GitRepository != nil && d.Connection == nil:
		gr := d.GitRepository
		cr, err := gitCredential(gr, d.Credential)
		if err != nil {
			return nil, err
		}
		o, err := gitOrigin(gr)
		if err != nil {
			return nil, err
		}
		return g.egressObjects(kobj.Owner{Kind: core.KindGitRepository, Name: gr.Name}, gr.Name, []origin{o}, cr, d.RuntimeAgents)
	}
	return nil, fmt.Errorf("egress: ConnectionDesired needs exactly one of Connection and GitRepository")
}

// egressObjects returns the objects of every origin - with the credential
// policy <c>-<o>-cred, identical on every origin, when cr is set - then
// adc-gwkeys-<c>.
func (g *Generator) egressObjects(owner kobj.Owner, c string, origins []origin, cr *credential, runtimeAgents []string) ([]core.Manifest, error) {
	var objs []*unstructured.Unstructured
	for _, o := range origins {
		name := c + "-" + o.name
		objs = append(objs,
			g.backend(owner, name, o),
			g.route(owner, name, c, o),
			g.accessPolicy(owner, name, c))
		if cr != nil {
			objs = append(objs, g.credentialPolicy(owner, name, cr))
		}
	}
	objs = append(objs, g.gatewayKeys(owner, c, runtimeAgents))
	return kobj.Manifests(objs...)
}

// connectionOrigins translates the origins of a Connection: an origin
// without rules gets no route rules (rule "all"), every console rule one
// route rule <r-id>-<method> per method, in stored order.
func connectionOrigins(c string, in []v1alpha1.EgressOrigin) ([]origin, error) {
	out := make([]origin, 0, len(in))
	for _, eo := range in {
		host, port, err := parseOrigin(eo.Origin)
		if err != nil {
			return nil, fmt.Errorf("egress: Connection %q origin %q: %w", c, eo.Name, err)
		}
		o := origin{name: eo.Name, host: host, port: port}
		for _, r := range eo.Rules {
			for _, m := range r.Methods {
				o.rules = append(o.rules, routeRule{
					name:   r.ID + "-" + strings.ToLower(string(m)),
					method: string(m),
					path:   r.Path,
				})
			}
		}
		out = append(out, o)
	}
	return out, nil
}

// GitOriginName is the fixed origin name of a GitRepository's derived
// egress (docs/06 §3.5).
const GitOriginName = "git"

// gitOrigin derives the one origin of a GitRepository from its url: route
// rules git-get and git-post on the url path (docs/06 §3.5; G1 SP-39), so
// smart-HTTP clone, fetch and push pass and everything else is denied.
func gitOrigin(gr *v1alpha1.GitRepository) (origin, error) {
	u, err := url.Parse(gr.Spec.URL)
	if err != nil {
		return origin{}, fmt.Errorf("egress: GitRepository %q url: %w", gr.Name, err)
	}
	path := strings.TrimSuffix(u.Path, "/")
	if path == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return origin{}, fmt.Errorf("egress: GitRepository %q url: need https://host[:port]/path", gr.Name) // DM-INV-19
	}
	host, port, err := parseOrigin(u.Scheme + "://" + u.Host)
	if err != nil {
		return origin{}, fmt.Errorf("egress: GitRepository %q url: %w", gr.Name, err)
	}
	return origin{name: GitOriginName, host: host, port: port, rules: []routeRule{
		{name: "git-get", method: "GET", path: path},
		{name: "git-post", method: "POST", path: path},
	}}, nil
}

// parseOrigin splits https://host[:port] (port default 443, docs/06 §3.4).
func parseOrigin(s string) (string, int64, error) {
	u, err := url.Parse(s)
	if err != nil {
		return "", 0, err
	}
	if u.Scheme != "https" || u.Host == "" {
		return "", 0, fmt.Errorf("not an https origin") // docs/00 §20.4
	}
	port := int64(443)
	if p := u.Port(); p != "" {
		n, err := strconv.ParseInt(p, 10, 64)
		if err != nil || n < 1 || n > 65535 {
			return "", 0, fmt.Errorf("invalid port %q", p)
		}
		port = n
	}
	return u.Hostname(), port, nil
}

// backend is AgentgatewayBackend <c>-<o>: the origin with TLS origination
// (SNI = host; the container's trusted CA roots, docs/06 §3.4).
func (g *Generator) backend(owner kobj.Owner, name string, o origin) *unstructured.Unstructured {
	u := kobj.New(AgentgatewayAPIVersion, "AgentgatewayBackend", g.cfg.ConsoleNamespace, name, owner)
	u.Object["spec"] = map[string]any{
		"static":   map[string]any{"host": o.host, "port": o.port},
		"policies": map[string]any{"tls": map[string]any{"sni": o.host}},
	}
	return u
}

// route is HTTPRoute <c>-<o> on the egress Gateway's listener http, without
// hostnames (path-prefix scheme, docs/06 §2.3, §3.4).
func (g *Generator) route(owner kobj.Owner, name, c string, o origin) *unstructured.Unstructured {
	prefix := "/c/" + c + "/" + o.name
	rules := o.rules
	if len(rules) == 0 {
		rules = []routeRule{{name: AllRuleName, path: "/"}}
	}
	out := make([]any, 0, len(rules))
	for _, r := range rules {
		match := map[string]any{"path": map[string]any{"type": "PathPrefix", "value": matchPath(prefix, r.path)}}
		if r.method != "" {
			match["method"] = r.method
		}
		out = append(out, map[string]any{
			"name":    r.name,
			"matches": []any{match},
			"filters": []any{
				map[string]any{"type": "URLRewrite", "urlRewrite": map[string]any{
					"hostname": o.host,
					"path":     map[string]any{"type": "ReplacePrefixMatch", "replacePrefixMatch": r.path},
				}},
				map[string]any{"type": "RequestHeaderModifier", "requestHeaderModifier": map[string]any{
					"remove": []any{g.cfg.TokenHeader},
				}},
			},
			"backendRefs": []any{map[string]any{"group": agentgatewayGroup, "kind": "AgentgatewayBackend", "name": name}},
		})
	}
	u := kobj.New(HTTPRouteAPIVersion, "HTTPRoute", g.cfg.ConsoleNamespace, name, owner)
	u.Object["spec"] = map[string]any{
		"parentRefs": []any{map[string]any{"name": g.cfg.GatewayName, "sectionName": GatewayListener}},
		"rules":      out,
	}
	return u
}

// matchPath is the prefixed path of a rule: /c/<c>/<o><path>, and
// /c/<c>/<o> for the path "/" (PathPrefix matches whole segments).
func matchPath(prefix, path string) string {
	if path == "/" {
		return prefix
	}
	return prefix + path
}

// routeTarget is the targetRefs entry of a policy on HTTPRoute <name>
// (the whole route, no sectionName).
func routeTarget(name string) []any {
	return []any{map[string]any{"group": gatewayAPIGroup, "kind": "HTTPRoute", "name": name}}
}

// accessPolicy is AgentgatewayPolicy <c>-<o>-access: the gateway token
// checked against the key set adc-gwkeys-<c> (docs/06 §2.4 item 3; G1
// SP-01: no prefix, secretRef without key).
func (g *Generator) accessPolicy(owner kobj.Owner, name, c string) *unstructured.Unstructured {
	u := kobj.New(AgentgatewayAPIVersion, "AgentgatewayPolicy", g.cfg.ConsoleNamespace, name+"-access", owner)
	u.Object["spec"] = map[string]any{
		"targetRefs": routeTarget(name),
		"traffic": map[string]any{"apiKeyAuthentication": map[string]any{
			"secretRef": map[string]any{"name": GatewayKeysName(c)},
			"location":  map[string]any{"header": map[string]any{"name": g.cfg.TokenHeader}},
		}},
	}
	return u
}

// gatewayKeys is ExternalSecret adc-gwkeys-<c>: one key per Runtime Agent
// allowed to use <c> (key = <a>, value = that agent's token; docs/06 §2.4
// item 3).
func (g *Generator) gatewayKeys(owner kobj.Owner, c string, runtimeAgents []string) *unstructured.Unstructured {
	data := make([]kobj.ExternalSecretData, 0, len(runtimeAgents))
	for _, a := range runtimeAgents {
		data = append(data, kobj.ExternalSecretData{SecretKey: a, RemoteKey: g.tokenStoreKey(a), Property: TokenProperty})
	}
	return kobj.ExternalSecret(g.cfg.ConsoleNamespace, GatewayKeysName(c), owner, g.cfg.TokenStore, data, nil)
}
