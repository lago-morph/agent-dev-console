package endpoints

// Side is one of the two sides an Endpoint can be exposed on.
type Side string

// The two sides.
const (
	SideInternal Side = "internal"
	SideExternal Side = "external"
)

// Config is the Helm configuration the resolver is built from. Preconditions
// of the constructor (docs/04 §4.2.15; a violation is a start-up error naming
// the Helm key, FR-144): base URLs are absolute (http / https) with no query
// or fragment and no trailing "/" (normalised); each configured side is
// served by exactly one instance that has a port for it (docs/06 §6.1).
type Config struct {
	InternalBaseURL string // inbound.internal.baseUrl ("" = side not configured)
	ExternalBaseURL string // inbound.external.baseUrl ("" = side not configured)
	// Instances are inbound.proxy.instances[]: name, sides, ports per side.
	Instances []ProxyInstance
}

// ProxyInstance is one Inbound Auth Proxy instance.
type ProxyInstance struct {
	Name  string       // Deployment and Service name, e.g. adc-inbound
	Sides []Side       // sides served; every configured side by exactly one instance
	Ports map[Side]int // e.g. internal 8080, external 8081
}

// EndpointURL is the URL of one Runtime Agent on one side of one Endpoint.
type EndpointURL struct {
	Endpoint string
	Side     Side
	URL      string // <base>/<endpoint>/<worker>-<model>
}

// EndpointResolver computes the URLs of Endpoints from the Helm base URLs
// (docs/04 §3.18, §4.2.15). All methods are pure and return no errors.
type EndpointResolver interface {
	SideConfigured(side Side) bool
	// EndpointBaseURL returns <base>/<endpoint>; ok is false if the side is
	// not configured.
	EndpointBaseURL(side Side, endpoint string) (string, bool)
	// URLs returns one EndpointURL per enabled and configured side of the
	// Endpoint: string concatenation with exactly one "/" between parts, e.g.
	// https://api.example.com + github + review + alpha →
	// https://api.example.com/github/review-alpha. Sides without a base URL
	// are skipped; a disabled Endpoint (no sides) yields none.
	URLs(endpoint, endpointType string, sides []Side, worker, model string) []EndpointURL
	// BasePath returns the path component of a side's base URL (routing
	// table, ingress match).
	BasePath(side Side) string
	// InstanceFor returns the proxy instance serving the side and its port.
	InstanceFor(side Side) (ProxyInstance, int, bool)
}
