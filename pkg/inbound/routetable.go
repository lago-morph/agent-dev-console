package inbound

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

// The routing table is the only contract between the console and the Inbound
// Auth Proxy (docs/04 §4.2.14). The Runtime Adapter generates it; it is
// committed to the GitOps repo with the other generated manifests and applied
// by ArgoCD. The format is defined by docs/06 §6.5 (authoritative);
// testdata/routes.yaml is that format with example values.
const (
	// RouteTableConfigMap is the name of the ConfigMap, in the console
	// namespace, that carries the routing table.
	RouteTableConfigMap = "adc-inbound-routes"
	// RouteTableKey is the data key of that ConfigMap holding the table.
	RouteTableKey = "routes.yaml"
	// RouteTableVersion is the value of RouteTable.Version.
	RouteTableVersion = 1
)

// RouteTable is serialised as YAML into ConfigMap adc-inbound-routes, key
// routes.yaml (docs/06 §6.5); the YAML keys are the json tags below. It
// carries only what authentication needs and never a secret value, only
// Secret names and keys. It is shared by all proxy instances; each loads only
// the sides it serves.
//
// It is built from one git tree (DM-INV-38). Its content is deterministic:
// Endpoints sorted by name, Routes by Endpoint, then Runtime Agent; the
// hashes change only when the content changes.
type RouteTable struct {
	Version int `json:"version"` // RouteTableVersion
	// Hash is "sha256:…" of everything below it, as computed by SetHashes.
	Hash string `json:"hash"`
	// Sides holds the configured sides only, keyed "internal" / "external".
	Sides map[string]SideConf `json:"sides"`
	// Upstream is the agentgateway inbound Gateway, e.g.
	// http://adc-ingress.<console-ns>.svc.cluster.local:8080.
	Upstream string       `json:"upstream"`
	Identity IdentityConf `json:"identity"`
	// Endpoints holds the enabled Endpoints only; a disabled one is omitted
	// (→ 404).
	Endpoints []EndpointEntry `json:"endpoints"`
	// Routes holds one entry per (enabled Endpoint, Runtime Agent)
	// subscription.
	Routes []Route `json:"routes"`
}

// SideConf is the configuration of one side.
type SideConf struct {
	BasePath string `json:"basePath"` // path of inbound.<side>.baseUrl
	Port     int    `json:"port"`     // inbound.proxy.instances[<instance>].ports.<side>
	Instance string `json:"instance"` // inbound.proxy.instances[].name serving this side
}

// IdentityConf configures the identity the proxy forwards.
type IdentityConf struct {
	SubjectPrefix string `json:"subjectPrefix"` // "endpoint:"
}

// EndpointEntry is one enabled Endpoint.
type EndpointEntry struct {
	Name  string   `json:"name"`
	Type  string   `json:"type"`  // open | webhook | bearer-token
	Sides []string `json:"sides"` // enabled sides
	// Credential is the Secret name and key in the console namespace
	// (docs/00 §19.2): adc-cred-<cred> / value for a credentialRef, the named
	// Secret / key for a secretRef; absent for open.
	Credential *SecretKey `json:"credential,omitempty"`
	Hash       string     `json:"hash"` // per-Endpoint hash, "sha256:…" (SetHashes)
	// Webhook is set for type webhook only.
	Webhook *WebhookEntry `json:"webhook,omitempty"`
}

// SecretKey names one key of a Secret in the console namespace.
type SecretKey struct {
	Secret string `json:"secret"`
	Key    string `json:"key"`
}

// WebhookEntry carries only what the proxy needs to authenticate and forward
// a webhook delivery (docs/06 §6.5). The signature format is fixed.
type WebhookEntry struct {
	// ForwardHeaders = the Endpoint's webhook.payload.includeHeaders; they are
	// not stripped (never authentication headers, DM-INV-42).
	ForwardHeaders []string `json:"forwardHeaders"`
}

// Route is one (enabled Endpoint, Runtime Agent) subscription.
type Route struct {
	Endpoint     string `json:"endpoint"`
	RuntimeAgent string `json:"runtimeAgent"` // <worker>-<model>
	Worker       string `json:"worker"`
	UpstreamPath string `json:"upstreamPath"` // /<endpoint>/<runtime-agent>
	// Filters is set only on routes of webhook Endpoints whose Worker has at
	// least one gitRepositoryRefs entry with filterTo (bead adc-eye.1,
	// docs/owner-review/2026-12-14-orch/adc-eye.1.md): one entry per
	// GitRepository of the Worker, in Worker order. With Filters the proxy
	// forwards a verified delivery only if it is a newly opened pull request
	// of one of these repositories that changes a file at or below its Path
	// (PRFilter); otherwise it answers 202 without forwarding. Absent = no
	// filtering (the table is unchanged for such routes).
	Filters []RepoFilter `json:"filters,omitempty"`
}

// RepoFilter is one GitRepository of a filtered route (bead adc-eye.1).
type RepoFilter struct {
	GitRepository string `json:"gitRepository"` // its name (logs only)
	URL           string `json:"url"`           // spec.url, the git remote
	// Path is the Worker's filterTo for this repository; "" = every pull
	// request of the repository passes.
	Path string `json:"path,omitempty"`
	// Auth is the repository's credential (spec.auth), used to list the pull
	// request's changed files from the provider API; absent = anonymous.
	Auth *RepoAuth `json:"auth,omitempty"`
}

// RepoAuth is a GitRepository credential: a Secret key in the console
// namespace and how the value is sent (v1alpha1.GitAuth).
type RepoAuth struct {
	Credential SecretKey `json:"credential"`
	Scheme     string    `json:"scheme"` // basic | bearer | header
	Username   string    `json:"username,omitempty"`
	HeaderName string    `json:"headerName,omitempty"`
	Format     string    `json:"format,omitempty"`
}

// SetHashes fills in the per-Endpoint hashes and then the table hash.
//
// docs/06 §6.5 defines the table hash as "of everything below" without
// fixing a serialisation, and the serialised form orders keys
// alphabetically, so "below" is not well defined. Provisional R0 decision
// (bead adc-mee, docs/owner-review/2026-12-14-orch/adc-mee.md): the hash
// input is the compact encoding/json serialisation of the value with its own
// Hash field empty — for an Endpoint, its EndpointEntry; for the table, the
// whole RouteTable after the Endpoint hashes are set. Equal content gives
// equal hashes; producer and consumer both use this function.
func SetHashes(t *RouteTable) error {
	for i := range t.Endpoints {
		e := t.Endpoints[i]
		e.Hash = ""
		h, err := hashOf(e)
		if err != nil {
			return err
		}
		t.Endpoints[i].Hash = h
	}
	c := *t
	c.Hash = ""
	h, err := hashOf(c)
	if err != nil {
		return err
	}
	t.Hash = h
	return nil
}

func hashOf(v any) (string, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}
