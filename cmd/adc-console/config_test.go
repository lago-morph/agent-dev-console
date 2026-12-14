package main

import (
	"testing"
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
		{"runtime.egressGateway.baseUrl", cfg.Runtime.EgressGateway.BaseURL, "http://adc-egress.adc-system.svc.cluster.local:8080"},
		{"runtime.kagent.harness.name", cfg.Runtime.Kagent.Harness.Name, "adc-kagent"},
		{"inbound.internal.baseUrl", cfg.Inbound.Internal.BaseURL, "https://adc-api.mvp.int.shareplay.com"},
		{"inbound.external.ingress.hostname", cfg.Inbound.External.Ingress.Hostname, "adc-api.shareplay.com"},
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
