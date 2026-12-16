package main

import (
	"fmt"
	"os"
	"time"

	"sigs.k8s.io/yaml"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/models"
)

// Config is the part of the Helm values the console reads (docs/04 §9.1),
// under the same keys: the chart renders them into a file mounted into the
// pod (flag --config). Keys the console does not read are ignored.
type Config struct {
	// ConsoleNamespace is the release namespace (the chart renders it).
	ConsoleNamespace string `json:"consoleNamespace"`

	// Mounts are the paths of the files the chart mounts into the pod.
	Mounts Mounts `json:"mounts"`

	Namespaces struct {
		// Runtime is namespaces.runtime (required).
		Runtime string `json:"runtime"`
	} `json:"namespaces"`

	Auth struct {
		OIDC struct {
			IssuerURL   string   `json:"issuerURL"`
			ClientID    string   `json:"clientID"`
			GroupsClaim string   `json:"groupsClaim"`
			Scopes      []string `json:"scopes"`
		} `json:"oidc"`
		// AdminGroup is auth.adminGroup (A-23).
		AdminGroup string `json:"adminGroup"`
	} `json:"auth"`

	GitOps struct {
		RepoURL      string `json:"repoUrl"`
		Branch       string `json:"branch"`
		Path         string `json:"path"`
		CommitAuthor struct {
			Name  string `json:"name"`
			Email string `json:"email"`
		} `json:"commitAuthor"`
		// FetchInterval is a Go duration ("30s"); "" is the store's default.
		FetchInterval string `json:"fetchInterval"`
	} `json:"gitops"`

	Runtime struct {
		Kagent struct {
			// A2AHost and A2APort are the kagent controller's A2A
			// Service; the session viewer reads sessions there
			// (runtime.kagent.a2aHost, a2aPort; defaults in
			// kagentControllerURL).
			A2AHost string `json:"a2aHost"`
			A2APort int    `json:"a2aPort"`
			Harness struct {
				Name  string `json:"name"`
				Image string `json:"image"`
			} `json:"harness"`
			DefaultTemplate struct {
				Name string `json:"name"`
				// Spec is the spec of the default AgentTemplate, copied
				// into every generated AgentTemplate (docs/06 §3.6.1).
				Spec map[string]any `json:"spec"`
			} `json:"defaultTemplate"`
		} `json:"kagent"`
		// EgressGateway: the agent-facing Connection URLs derive from the
		// Gateway name and listener port (docs/06 §2.3, owner decision A6).
		EgressGateway struct {
			Name         string `json:"name"`
			ListenerPort int    `json:"listenerPort"`
		} `json:"egressGateway"`
	} `json:"runtime"`

	// Endpoints is the console URL block (endpoints.external.url, FR-141).
	Endpoints struct {
		External struct {
			URL string `json:"url"`
		} `json:"external"`
	} `json:"endpoints"`

	Inbound struct {
		Internal InboundSide `json:"internal"`
		External InboundSide `json:"external"`
		Proxy    struct {
			Instances []struct {
				Name  string         `json:"name"`
				Sides []string       `json:"sides"`
				Ports map[string]int `json:"ports"`
			} `json:"instances"`
		} `json:"proxy"`
		IngressGateway struct {
			Name         string `json:"name"`
			ListenerPort int    `json:"listenerPort"`
		} `json:"ingressGateway"`
		// KagentBackend is the AgentgatewayBackend of the kagent A2A
		// listener the inbound routes send to (docs/06 §6.1).
		KagentBackend struct {
			Name string `json:"name"`
		} `json:"kagentBackend"`
	} `json:"inbound"`

	Models models.Values `json:"models"`

	// Defaults is the defaults block, parsed by pkg/storage/defaults.
	Defaults map[string]any `json:"defaults"`

	Secrets struct {
		StoreRef struct {
			v1alpha1.SecretStoreRef `json:",inline"`
			// Create is secrets.storeRef.create: the chart renders this
			// store, Kubernetes-backed, so Credential values stay in
			// Kubernetes and get no PushSecret (docs/06 §3.1.1).
			Create bool `json:"create"`
		} `json:"storeRef"`
		RemoteKeyPrefix string `json:"remoteKeyPrefix"`
	} `json:"secrets"`

	GitRepositories struct {
		CloneRoot                 string `json:"cloneRoot"`
		CloneInstructionsTemplate string `json:"cloneInstructionsTemplate"`
	} `json:"gitRepositories"`

	// Telemetry is the telemetry block (FR-150; docs/04 §3.15, §9.1).
	Telemetry struct {
		OTLP struct {
			// Endpoint is telemetry.otlp.endpoint, the collector.
			Endpoint string `json:"endpoint"`
			// Protocol is telemetry.otlp.protocol: grpc or http.
			Protocol string `json:"protocol"`
		} `json:"otlp"`
		// ResourceAttributes is telemetry.resourceAttributes.
		ResourceAttributes map[string]string `json:"resourceAttributes"`
	} `json:"telemetry"`
}

// Mounts are the paths of the mounted files and the writable work
// directory, as the chart renders them (key mounts).
type Mounts struct {
	// AdminSubjects is the admin subject list (ConfigMap adc-admins).
	AdminSubjects string `json:"adminSubjects"`
	// GitopsToken is the GitOps token (gitops.credential Secret).
	GitopsToken string `json:"gitopsToken"`
	// OIDCClientSecret is auth.oidc.clientSecret.
	OIDCClientSecret string `json:"oidcClientSecret"`
	// WorkDir is writable; the GitOps clone is <workDir>/repo.
	WorkDir string `json:"workDir"`
}

// InboundSide is inbound.<side>.
type InboundSide struct {
	BaseURL string `json:"baseUrl"`
	Ingress *struct {
		Gateway struct {
			Name        string `json:"name"`
			Namespace   string `json:"namespace"`
			SectionName string `json:"sectionName"`
		} `json:"gateway"`
		Hostname string `json:"hostname"`
	} `json:"ingress"`
	DNS *struct {
		Provider string `json:"provider"`
		Zone     string `json:"zone"`
	} `json:"dns"`
}

// LoadConfig reads the configuration file. Missing required keys are
// start-up errors naming the Helm key (FR-144).
func LoadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseConfig(data)
}

// ParseConfig parses the configuration (YAML or JSON).
func ParseConfig(data []byte) (*Config, error) {
	var c Config
	if err := yaml.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("config: %w", err)
	}
	for _, r := range []struct{ key, value string }{
		{"namespaces.runtime", c.Namespaces.Runtime},
		{"auth.oidc.issuerURL", c.Auth.OIDC.IssuerURL},
		{"auth.oidc.clientID", c.Auth.OIDC.ClientID},
		{"gitops.repoUrl", c.GitOps.RepoURL},
		{"gitops.branch", c.GitOps.Branch},
		{"gitops.path", c.GitOps.Path},
		{"gitops.commitAuthor.name", c.GitOps.CommitAuthor.Name},
		{"gitops.commitAuthor.email", c.GitOps.CommitAuthor.Email},
		{"endpoints.external.url", c.Endpoints.External.URL},
		{"gitRepositories.cloneRoot", c.GitRepositories.CloneRoot},
		{"secrets.storeRef.name", c.Secrets.StoreRef.Name},
	} {
		if r.value == "" {
			return nil, fmt.Errorf("config: %s is required", r.key)
		}
	}
	if c.GitOps.FetchInterval != "" {
		if _, err := time.ParseDuration(c.GitOps.FetchInterval); err != nil {
			return nil, fmt.Errorf("config: gitops.fetchInterval: %w", err)
		}
	}
	return &c, nil
}

// fetchInterval is gitops.fetchInterval (0 = the store's default).
func (c *Config) fetchInterval() time.Duration {
	d, _ := time.ParseDuration(c.GitOps.FetchInterval)
	return d
}

// The kagent controller's A2A Service when runtime.kagent.a2aHost / a2aPort
// are not set (docs/06 §6.1, SP-16).
const (
	defaultKagentA2AHost = "kagent-controller.kagent.svc.cluster.local"
	defaultKagentA2APort = 8083
)

// kagentControllerURL is the base URL of the kagent controller's API, from
// runtime.kagent.a2aHost and a2aPort: the session viewer's SessionReader
// reads there (docs/00-inputs.md §29).
func (c *Config) kagentControllerURL() string {
	host, port := c.Runtime.Kagent.A2AHost, c.Runtime.Kagent.A2APort
	if host == "" {
		host = defaultKagentA2AHost
	}
	if port == 0 {
		port = defaultKagentA2APort
	}
	return fmt.Sprintf("http://%s:%d", host, port)
}
