package main

import (
	"reflect"
	"testing"

	"github.com/lago-morph/agent-dev-console/pkg/endpoints"
	"github.com/lago-morph/agent-dev-console/pkg/ingress/gatewayapi"
	"github.com/lago-morph/agent-dev-console/pkg/runtime/kagent"
	"github.com/lago-morph/agent-dev-console/pkg/runtime/kagent/agent"
	"github.com/lago-morph/agent-dev-console/pkg/runtime/kagent/egress"
	"github.com/lago-morph/agent-dev-console/pkg/runtime/kagent/inbound"
	"github.com/lago-morph/agent-dev-console/pkg/secretstore/eso"
)

// TestChartConfig reads the configuration exactly as charts/adc renders it
// (ConfigMap adc-config, key values.yaml; testdata rendered with
// charts/adc/ci/values-mvp.yaml) and fills the options from it.
func TestChartConfig(t *testing.T) {
	cfg, err := LoadConfig("testdata/adc-config.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ key, got, want string }{
		{"consoleNamespace", cfg.ConsoleNamespace, "adc-system"},
		{"namespaces.runtime", cfg.Namespaces.Runtime, "adc-runtime"},
		{"auth.adminGroup", cfg.Auth.AdminGroup, "adc-admins"},
		{"gitops.path", cfg.GitOps.Path, "console"},
		{"runtime.egressGateway.name", cfg.Runtime.EgressGateway.Name, "adc-egress"},
		{"runtime.kagent.harness.name", cfg.Runtime.Kagent.Harness.Name, "adc-kagent"},
		{"inbound.internal.baseUrl", cfg.Inbound.Internal.BaseURL, "https://adc-api.mvp.int.shareplay.com"},
		{"inbound.external.ingress.hostname", cfg.Inbound.External.Ingress.Hostname, "adc-api.shareplay.com"},
		{"telemetry.otlp.endpoint", cfg.Telemetry.OTLP.Endpoint, "http://otel-collector.observability.svc:4317"},
		{"telemetry.otlp.protocol", cfg.Telemetry.OTLP.Protocol, "grpc"},
		{"telemetry.resourceAttributes", cfg.Telemetry.ResourceAttributes["deployment.environment"], "mvp"},
		{"inbound.ingressGateway.name", cfg.Inbound.IngressGateway.Name, "adc-ingress"},
		{"secrets.storeRef.kind", cfg.Secrets.StoreRef.Kind, "ClusterSecretStore"},
		{"secrets.storeRef.name", cfg.Secrets.StoreRef.Name, "platform-store"},
		{"mounts.workDir", cfg.Mounts.WorkDir, "/var/lib/adc"},
	} {
		if c.got != c.want {
			t.Errorf("%s = %q, want %q", c.key, c.got, c.want)
		}
	}
	if len(cfg.Inbound.Proxy.Instances) != 1 || len(cfg.Models.Providers["anthropic"].Models) != 4 || len(cfg.Defaults) != 7 {
		t.Errorf("proxy instances, models or defaults not read: %+v", cfg)
	}

	var o Options
	o.fromConfig(cfg, "pod-ns")
	want := Options{
		Namespace: "adc-system", CloneDir: "/var/lib/adc/repo",
		GitTokenFile: "/etc/adc/secrets/gitops/token", OIDCClientSecretFile: "/etc/adc/secrets/oidc/clientSecret",
		AdminSubjectsFile: "/etc/adc/admins/subjects",
	}
	if o != want {
		t.Errorf("options from the configuration:\n%+v\nwant\n%+v", o, want)
	}

	// Flags win; without consoleNamespace the pod namespace is used.
	o = Options{CloneDir: "/x", GitTokenFile: "/t"}
	cfg.ConsoleNamespace = ""
	o.fromConfig(cfg, "pod-ns")
	if o.Namespace != "pod-ns" || o.CloneDir != "/x" || o.GitTokenFile != "/t" {
		t.Errorf("flags or pod namespace not kept: %+v", o)
	}
}

// TestKagentConfig: the configuration of the kagent adapter and of the side
// routes from the chart's adc-config (docs/04 §9.1).
func TestKagentConfig(t *testing.T) {
	cfg, err := LoadConfig("testdata/adc-config.yaml")
	if err != nil {
		t.Fatal(err)
	}
	want := kagent.Config{
		ConsoleNamespace: "adc-system", RuntimeNamespace: "adc-runtime",
		HarnessImage:        "10.96.200.10:5000/adc-harness@sha256:7582838a5ff5ac511e320844e9d66f40d7eb24658c98e4022c505454e7c27338",
		DefaultTemplateName: "adc-default-kagent",
		Agent: agent.Config{
			HarnessName: "adc-kagent", DefaultTemplateSpec: map[string]any{},
			CommonFields: []string{"stream", "defaultHeaders"},
		},
		Egress:  egress.Config{GatewayName: "adc-egress", ListenerPort: 8080},
		Inbound: inbound.Config{IngressGateway: "adc-ingress", KagentBackend: "adc-kagent-a2a"},
	}
	if got := kagentConfig(cfg, "adc-system"); !reflect.DeepEqual(got, want) {
		t.Errorf("kagentConfig:\n%+v\nwant\n%+v", got, want)
	}
	wantIngress := gatewayapi.Config{
		ConsoleNamespace: "adc-system",
		ProxyInstances: []endpoints.ProxyInstance{{Name: "adc-inbound",
			Sides: []endpoints.Side{endpoints.SideInternal, endpoints.SideExternal},
			Ports: map[endpoints.Side]int{endpoints.SideInternal: 8080, endpoints.SideExternal: 8081}}},
	}
	if got := ingressConfig(cfg, "adc-system"); !reflect.DeepEqual(got, wantIngress) {
		t.Errorf("ingressConfig:\n%+v\nwant\n%+v", got, wantIngress)
	}

}

// TestESOConfig: the ESO secret store's configuration from the chart's
// adc-config; a store the chart creates is Kubernetes-backed.
func TestESOConfig(t *testing.T) {
	cfg, err := LoadConfig("testdata/adc-config.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if got := esoConfig(cfg, "adc-system"); !reflect.DeepEqual(got, eso.Config{ConsoleNamespace: "adc-system"}) {
		t.Errorf("esoConfig = %+v", got)
	}
	cfg.Secrets.StoreRef.Create = true
	if got := esoConfig(cfg, "adc-system").KubernetesStore; got == nil || *got != (eso.StoreRef{Kind: "ClusterSecretStore", Name: "platform-store"}) {
		t.Errorf("created store: KubernetesStore = %+v", got)
	}
}

// TestKagentControllerURL: the session viewer reads kagent at
// runtime.kagent.a2aHost:a2aPort of the chart's adc-config; unset keys fall
// back to kagent-controller.kagent.svc.cluster.local:8083.
func TestKagentControllerURL(t *testing.T) {
	cfg, err := LoadConfig("testdata/adc-config.yaml")
	if err != nil {
		t.Fatal(err)
	}
	const want = "http://kagent-controller.kagent.svc.cluster.local:8083"
	if got := cfg.kagentControllerURL(); got != want {
		t.Errorf("chart: %q, want %q", got, want)
	}
	cfg.Runtime.Kagent.A2AHost, cfg.Runtime.Kagent.A2APort = "", 0
	if got := cfg.kagentControllerURL(); got != want {
		t.Errorf("defaults: %q, want %q", got, want)
	}
	cfg.Runtime.Kagent.A2AHost, cfg.Runtime.Kagent.A2APort = "kagent.example", 9000
	if got := cfg.kagentControllerURL(); got != "http://kagent.example:9000" {
		t.Errorf("set: %q", got)
	}
}
