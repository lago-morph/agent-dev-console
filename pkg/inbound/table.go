package inbound

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	"sigs.k8s.io/yaml"
)

// Table is a routing table as loaded by one proxy instance: only the entries
// of the sides the instance serves (docs/04 §3.17, §4.2.14 "RouteTable (load
// by C17)"). A Table is never changed after ParseTable returns, so a request
// can keep using the Table it started with while a newer one is applied.
type Table struct {
	// Hash is the table hash of routes.yaml.
	Hash string
	// Upstream is the agentgateway inbound Gateway the proxy forwards to.
	Upstream *url.URL
	// SubjectPrefix is identity.subjectPrefix ("endpoint:").
	SubjectPrefix string

	sides     map[string]SideConf
	endpoints map[string]map[string]*EndpointEntry // side → name → entry
	routes    map[routeKey]Route
	secrets   []SecretKey
}

type routeKey struct{ endpoint, runtimeAgent string }

// ParseTable decodes routes.yaml and keeps the sides listed in serve. It
// rejects, with an error and no Table: invalid YAML or unknown keys, a version
// other than RouteTableVersion, a missing or malformed upstream, an Endpoint
// of unknown type or without the credential its type needs, a duplicate
// Endpoint name, a duplicate (endpoint, runtimeAgent) route, a route naming
// an Endpoint that is not in endpoints, and a table or Endpoint hash that
// differs from the one SetHashes computes.
func ParseTable(data []byte, serve []string) (*Table, error) {
	var rt RouteTable
	if err := yaml.UnmarshalStrict(data, &rt); err != nil {
		return nil, fmt.Errorf("routing table: %w", err)
	}
	if rt.Version != RouteTableVersion {
		return nil, fmt.Errorf("routing table: unsupported version %d", rt.Version)
	}
	up, err := url.Parse(rt.Upstream)
	if err != nil || (up.Scheme != "http" && up.Scheme != "https") || up.Host == "" ||
		up.RawQuery != "" || up.Fragment != "" || up.User != nil {
		return nil, errors.New("routing table: upstream is not an http(s) URL with a host")
	}

	check := rt
	check.Endpoints = append([]EndpointEntry(nil), rt.Endpoints...)
	if err := SetHashes(&check); err != nil {
		return nil, fmt.Errorf("routing table: %w", err)
	}
	if check.Hash != rt.Hash {
		return nil, errors.New("routing table: hash does not match the content")
	}

	t := &Table{
		Hash:          rt.Hash,
		Upstream:      up,
		SubjectPrefix: rt.Identity.SubjectPrefix,
		sides:         map[string]SideConf{},
		endpoints:     map[string]map[string]*EndpointEntry{},
		routes:        map[routeKey]Route{},
	}
	served := map[string]bool{}
	for _, s := range serve {
		served[s] = true
		if sc, ok := rt.Sides[s]; ok {
			sc.BasePath = strings.TrimSuffix(sc.BasePath, "/")
			t.sides[s] = sc
			t.endpoints[s] = map[string]*EndpointEntry{}
		}
	}

	names := map[string]bool{}
	for i := range rt.Endpoints {
		e := &rt.Endpoints[i]
		if e.Hash != check.Endpoints[i].Hash {
			return nil, fmt.Errorf("routing table: hash of Endpoint %q does not match its content", e.Name)
		}
		if names[e.Name] {
			return nil, fmt.Errorf("routing table: duplicate Endpoint %q", e.Name)
		}
		names[e.Name] = true
		switch e.Type {
		case TypeOpen:
		case TypeBearerToken, TypeWebhook:
			if e.Credential == nil || e.Credential.Secret == "" || e.Credential.Key == "" {
				return nil, fmt.Errorf("routing table: Endpoint %q of type %s has no credential", e.Name, e.Type)
			}
		default:
			return nil, fmt.Errorf("routing table: Endpoint %q has unknown type %q", e.Name, e.Type)
		}
		loaded := false
		for _, s := range e.Sides {
			if m, ok := t.endpoints[s]; ok {
				m[e.Name] = e
				loaded = true
			}
		}
		if loaded && e.Credential != nil {
			t.secrets = append(t.secrets, *e.Credential)
		}
	}

	for _, r := range rt.Routes {
		if !names[r.Endpoint] {
			return nil, fmt.Errorf("routing table: route %s/%s names an unknown Endpoint", r.Endpoint, r.RuntimeAgent)
		}
		k := routeKey{r.Endpoint, r.RuntimeAgent}
		if _, dup := t.routes[k]; dup {
			return nil, fmt.Errorf("routing table: duplicate route %s/%s", r.Endpoint, r.RuntimeAgent)
		}
		t.routes[k] = r
		if loadedEndpoint(t, r.Endpoint) {
			for _, f := range r.Filters {
				if f.Auth != nil {
					t.secrets = append(t.secrets, f.Auth.Credential)
				}
			}
		}
	}
	return t, nil
}

// loadedEndpoint reports whether Endpoint name is loaded on a side of this
// instance.
func loadedEndpoint(t *Table, name string) bool {
	for _, m := range t.endpoints {
		if _, ok := m[name]; ok {
			return true
		}
	}
	return false
}

// BasePath returns the base path of a side this instance serves ("" for the
// root), and false if the table has no such side for this instance.
func (t *Table) BasePath(side string) (string, bool) {
	sc, ok := t.sides[side]
	return sc.BasePath, ok
}

// Endpoint returns the Endpoint named name if it is loaded and enabled on
// side (step 2 of docs/04 §3.17). Unknown, disabled and not-on-this-side
// Endpoints are all reported as false.
func (t *Table) Endpoint(side, name string) (*EndpointEntry, bool) {
	e, ok := t.endpoints[side][name]
	return e, ok
}

// Route returns the route (endpoint, runtimeAgent) (step 4b of docs/04
// §3.17): false for an unknown Runtime Agent and for a Worker not subscribed
// to the Endpoint alike.
func (t *Table) Route(endpoint, runtimeAgent string) (Route, bool) {
	r, ok := t.routes[routeKey{endpoint, runtimeAgent}]
	return r, ok
}

// Secrets returns the credential Secrets and keys of the loaded Endpoints,
// then of the GitRepository filters of their routes (adc-eye.1), in table
// order (duplicates possible).
func (t *Table) Secrets() []SecretKey {
	return append([]SecretKey(nil), t.secrets...)
}

// Target is a request target split by SplitTarget.
type Target struct {
	Endpoint     string
	RuntimeAgent string
	// Rest is the path after /<endpoint>/<runtimeAgent>, raw ("" or starting
	// with "/").
	Rest string
	// RawQuery is the query as received, without the "?"; HasQuery tells an
	// empty query ("…?") from none.
	RawQuery string
	HasQuery bool
}

// SplitTarget splits a raw request target (http.Request.RequestURI) received
// on a side with base path basePath into /<e>/<a><rest>?<query> (step 1 of
// docs/04 §3.17). Nothing is decoded, re-encoded or normalised: segments are
// compared byte for byte, so an encoded "/" stays inside its segment. It
// returns false when the target does not start with basePath followed by
// "/", or has fewer than two non-empty segments after it.
func SplitTarget(requestURI, basePath string) (Target, bool) {
	path, query, hasQuery := strings.Cut(requestURI, "?")
	basePath = strings.TrimSuffix(basePath, "/")
	rest, ok := strings.CutPrefix(path, basePath)
	if !ok || !strings.HasPrefix(rest, "/") {
		return Target{}, false
	}
	rest = rest[1:]
	e, rest, ok := strings.Cut(rest, "/")
	if !ok || e == "" {
		return Target{}, false
	}
	a := rest
	if i := strings.IndexByte(rest, '/'); i >= 0 {
		a, rest = rest[:i], rest[i:]
	} else {
		rest = ""
	}
	if a == "" {
		return Target{}, false
	}
	return Target{Endpoint: e, RuntimeAgent: a, Rest: rest, RawQuery: query, HasQuery: hasQuery}, true
}
