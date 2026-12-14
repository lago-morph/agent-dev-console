package endpoints

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
)

// Helm keys named in constructor errors (FR-144).
const (
	keyInternalBaseURL = "inbound.internal.baseUrl"
	keyExternalBaseURL = "inbound.external.baseUrl"
	keyInstances       = "inbound.proxy.instances"
)

// Field error codes of the constructor.
const (
	CodeInvalidBaseURL     = "InvalidBaseUrl"
	CodeSideNotServed      = "SideNotServed"
	CodeSideServedTwice    = "SideServedTwice"
	CodeInstancePortAbsent = "InstancePortMissing"
)

// sides is the canonical side order used for every list the resolver returns.
var sides = []Side{SideInternal, SideExternal}

type sideConf struct {
	base     string // normalised base URL, "" = not configured
	basePath string
	instance ProxyInstance
	port     int
}

type resolver struct {
	sides map[Side]sideConf
}

var _ EndpointResolver = (*resolver)(nil)

// New builds the resolver from the Helm configuration (docs/04 §4.2.15).
// Base URLs must be absolute http / https URLs without query or fragment; a
// trailing "/" is removed. An empty base URL means the side is not configured
// (docs/00 §19.6 Q-51; the required internal base URL is withdrawn, A-19).
// Each configured side must be served by exactly one instance with a port for
// it (docs/06 §6.1). A violation is a *errs.ValidationError whose field paths
// are the Helm keys.
func New(cfg Config) (EndpointResolver, error) {
	r := &resolver{sides: map[Side]sideConf{}}
	var fe []errs.FieldError
	for _, s := range sides {
		key, raw := keyInternalBaseURL, cfg.InternalBaseURL
		if s == SideExternal {
			key, raw = keyExternalBaseURL, cfg.ExternalBaseURL
		}
		if raw == "" {
			continue
		}
		base, path, err := normalise(raw)
		if err != nil {
			fe = append(fe, errs.FieldError{Path: key, Code: CodeInvalidBaseURL, Message: err.Error()})
			continue
		}
		c := sideConf{base: base, basePath: path}
		var found []ProxyInstance
		for _, in := range cfg.Instances {
			for _, is := range in.Sides {
				if is == s {
					found = append(found, in)
					break
				}
			}
		}
		switch {
		case len(found) == 0:
			fe = append(fe, errs.FieldError{Path: keyInstances, Code: CodeSideNotServed,
				Message: fmt.Sprintf("no instance serves the %s side", s)})
		case len(found) > 1:
			fe = append(fe, errs.FieldError{Path: keyInstances, Code: CodeSideServedTwice,
				Message: fmt.Sprintf("the %s side is served by %d instances (%s, %s); exactly one is allowed", s, len(found), found[0].Name, found[1].Name)})
		case found[0].Ports[s] <= 0:
			fe = append(fe, errs.FieldError{Path: keyInstances, Code: CodeInstancePortAbsent,
				Message: fmt.Sprintf("instance %s serves the %s side but has no port for it", found[0].Name, s)})
		default:
			c.instance = copyInstance(found[0])
			c.port = found[0].Ports[s]
		}
		r.sides[s] = c
	}
	if len(fe) > 0 {
		return nil, &errs.ValidationError{Fields: fe}
	}
	return r, nil
}

// normalise checks a base URL and returns it without trailing "/" and its
// path component.
func normalise(raw string) (base, path string, err error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", "", fmt.Errorf("not a URL: %v", err)
	}
	switch {
	case u.Scheme != "http" && u.Scheme != "https":
		return "", "", fmt.Errorf("%q: scheme must be http or https", raw)
	case u.Host == "":
		return "", "", fmt.Errorf("%q: not an absolute URL", raw)
	case u.RawQuery != "" || u.ForceQuery:
		return "", "", fmt.Errorf("%q: must not have a query", raw)
	case u.Fragment != "" || strings.Contains(raw, "#"):
		return "", "", fmt.Errorf("%q: must not have a fragment", raw)
	}
	base = strings.TrimRight(raw, "/")
	u, err = url.Parse(base)
	if err != nil {
		return "", "", fmt.Errorf("not a URL: %v", err)
	}
	return base, u.EscapedPath(), nil
}

func copyInstance(in ProxyInstance) ProxyInstance {
	out := ProxyInstance{Name: in.Name, Sides: append([]Side(nil), in.Sides...), Ports: make(map[Side]int, len(in.Ports))}
	for k, v := range in.Ports {
		out.Ports[k] = v
	}
	return out
}

// SideConfigured implements EndpointResolver.
func (r *resolver) SideConfigured(side Side) bool {
	_, ok := r.sides[side]
	return ok
}

// EndpointBaseURL implements EndpointResolver.
func (r *resolver) EndpointBaseURL(side Side, endpoint string) (string, bool) {
	c, ok := r.sides[side]
	if !ok {
		return "", false
	}
	return c.base + "/" + endpoint, true
}

// URLs implements EndpointResolver. The URLs come in the order internal,
// external, whatever the order of sides; a side listed twice yields one URL.
// endpointType does not change the URL (a webhook Endpoint uses the Endpoint
// URL, docs/07 IT-EP-09).
func (r *resolver) URLs(endpoint, _ string, enabled []Side, worker, model string) []EndpointURL {
	var out []EndpointURL
	for _, s := range sides {
		if !containsSide(enabled, s) {
			continue
		}
		base, ok := r.EndpointBaseURL(s, endpoint)
		if !ok {
			continue
		}
		out = append(out, EndpointURL{Endpoint: endpoint, Side: s, URL: base + "/" + worker + "-" + model})
	}
	return out
}

func containsSide(list []Side, s Side) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// BasePath implements EndpointResolver; "" for a base URL without path or an
// unconfigured side.
func (r *resolver) BasePath(side Side) string { return r.sides[side].basePath }

// InstanceFor implements EndpointResolver.
func (r *resolver) InstanceFor(side Side) (ProxyInstance, int, bool) {
	c, ok := r.sides[side]
	if !ok {
		return ProxyInstance{}, 0, false
	}
	return copyInstance(c.instance), c.port, true
}
