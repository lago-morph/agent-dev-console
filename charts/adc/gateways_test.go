package chart

import (
	"slices"
	"testing"
)

func listenerOf(t *testing.T, g object) map[string]any {
	t.Helper()
	ls := list(get(g, "spec", "listeners"))
	if len(ls) != 1 {
		t.Fatalf("Gateway %s has %d listeners", str(g, "metadata", "name"), len(ls))
	}
	return ls[0].(map[string]any)
}

// docs/06 §2.2, §6.1, docs/04 §9.3, adc-w0t C-5: names, listeners, ports,
// ClusterIP parameters, TLS Secret, target annotation, console route.
func TestGateways(t *testing.T) {
	objs := wantOK(t)
	if str(mustFind(t, objs, "AgentgatewayParameters", "adc-clusterip"), "spec", "service", "spec", "type") != "ClusterIP" {
		t.Error("adc-clusterip is not ClusterIP")
	}
	for _, n := range []string{"adc-egress", "adc-ingress"} {
		g := mustFind(t, objs, "Gateway", n)
		if str(g, "spec", "infrastructure", "parametersRef", "name") != "adc-clusterip" {
			t.Errorf("%s has no parametersRef", n)
		}
		l := listenerOf(t, g)
		if str(l, "name") != "http" || l["port"] != float64(8080) || str(l, "allowedRoutes", "namespaces", "from") != "Same" {
			t.Errorf("%s listener %v", n, l)
		}
	}
	b := mustFind(t, objs, "AgentgatewayBackend", "adc-kagent-a2a")
	if str(b, "spec", "a2a", "host") != "kagent-controller.kagent.svc.cluster.local" || get(b, "spec", "a2a", "port") != float64(8083) {
		t.Errorf("backend %v", b["spec"])
	}
	edge := mustFind(t, objs, "Gateway", "adc-edge")
	if l := listenerOf(t, edge); str(l, "name") != "http" || l["port"] != float64(80) || str(l, "protocol") != "HTTP" {
		t.Errorf("adc-edge listener %v", l)
	}
	if get(edge, "spec", "infrastructure") != nil {
		t.Error("adc-edge must keep agentgateway's default Service type")
	}
	if a := str(edge, "metadata", "annotations", "external-dns.kubernetes.io/target"); a != "e0ca3b1c-b233-46ec-98af-bc551995c1f6.cfargotunnel.com" {
		t.Errorf("adc-edge target annotation %q", a)
	}
	in := listenerOf(t, mustFind(t, objs, "Gateway", "adc-internal"))
	if str(in, "name") != "https" || in["port"] != float64(443) || str(list(get(in, "tls", "certificateRefs"))[0], "name") != "adc-internal-tls" {
		t.Errorf("adc-internal listener %v", in)
	}
	r := mustFind(t, objs, "HTTPRoute", "adc-console")
	if p := list(get(r, "spec", "parentRefs"))[0]; str(p, "name") != "adc-edge" || str(p, "sectionName") != "http" {
		t.Errorf("console route parent %v", p)
	}
	if h := list(get(r, "spec", "hostnames")); !slices.Equal(h, []any{"adc.shareplay.com"}) {
		t.Errorf("console route hostnames %v", h)
	}
	pol := mustFind(t, objs, "AgentgatewayPolicy", "adc-gateways-tracing")
	var targets []string
	for _, tr := range list(get(pol, "spec", "targetRefs")) {
		targets = append(targets, str(tr, "name"))
	}
	if !slices.Equal(targets, []string{"adc-egress", "adc-ingress", "adc-edge", "adc-internal"}) || str(pol, "spec", "frontend", "tracing", "protocol") != "GRPC" {
		t.Errorf("tracing policy %v", pol["spec"])
	}
	if find(wantOK(t, nest("telemetry.agentgateway.configureTracing", false)), "AgentgatewayPolicy", "adc-gateways-tracing") != nil {
		t.Error("tracing policy rendered although disabled")
	}
	// With a TLS Secret the edge listener is https and the sides must name it.
	tls := nest("ingress.gateway", map[string]any{"listenerPort": 8443, "tls": map[string]any{"secretName": "adc-edge-tls"}})
	wantErr(t, "inbound.external.ingress.gateway.sectionName: must be \"https\"", tls)
	objs = wantOK(t, tls, nest("inbound.external.ingress.gateway.sectionName", "https"))
	if l := listenerOf(t, mustFind(t, objs, "Gateway", "adc-edge")); str(l, "protocol") != "HTTPS" || l["port"] != float64(8443) {
		t.Errorf("adc-edge TLS listener %v", l)
	}
}

// IT-HELM-02 (render part): a side without ingress renders no side Gateway;
// the external side on the edge Gateway renders no second Gateway.
func TestSideWithoutIngress(t *testing.T) {
	objs := wantOK(t, nest("inbound.internal", map[string]any{"baseUrl": "http://adc-inbound.adc-system.svc:8080", "ingress": nil}))
	if find(objs, "Gateway", "adc-internal") != nil {
		t.Error("adc-internal rendered for a side without ingress")
	}
	n := 0
	for _, o := range objs {
		if o.kind() == "Gateway" && str(o, "metadata", "name") == "adc-edge" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("%d Gateways adc-edge", n)
	}
	objs = wantOK(t, nest("ingress.profile", "none"))
	if find(objs, "Gateway", "adc-edge") != nil || find(objs, "HTTPRoute", "adc-console") != nil {
		t.Error("edge rendered with ingress.profile none")
	}
}

// IT-HELM-05 (render part), IT-HELM-07: Harness and default AgentTemplate in
// namespaces.runtime.
func TestHarnessAndTemplate(t *testing.T) {
	objs := wantOK(t)
	h := mustFind(t, objs, "Harness", "adc-kagent")
	if str(h, "metadata", "namespace") != "adc-runtime" ||
		str(h, "spec", "workload", "image") != "10.96.200.10:5000/adc-harness@sha256:7582838a5ff5ac511e320844e9d66f40d7eb24658c98e4022c505454e7c27338" ||
		str(h, "spec", "substrate", "workerPoolRef", "name") != "kagent-default" || str(h, "spec", "substrate", "snapshotPolicy", "location") == "" {
		t.Errorf("Harness %v", h)
	}
	tpl := mustFind(t, objs, "AgentTemplate", "adc-default-kagent")
	if str(tpl, "metadata", "namespace") != "adc-runtime" || len(get(tpl, "spec").(map[string]any)) != 0 {
		t.Errorf("default AgentTemplate %v", tpl)
	}
	spec := map[string]any{"tools": []any{map[string]any{"mcp": map[string]any{"server": map[string]any{"name": "m", "kind": "RemoteMCPServer"}}}}}
	objs = wantOK(t, nest("runtime.kagent.defaultTemplate", map[string]any{"name": "platform", "spec": spec}))
	if str(list(get(mustFind(t, objs, "AgentTemplate", "platform"), "spec", "tools"))[0], "mcp", "server", "name") != "m" {
		t.Error("defaultTemplate.spec not rendered")
	}
}

// IT-HELM-08: runtime objects in namespaces.runtime (also team-agents),
// everything else in namespaces.console (ArgoCD objects in its own
// namespace); the chart creates exactly these two Namespaces (owner decision
// 2026-12-14, review B7).
func TestNamespacesPlacement(t *testing.T) {
	objs := wantOK(t, nest("namespaces.runtime", "team-agents"))
	for _, o := range objs {
		ns := str(o, "metadata", "namespace")
		switch k := o.kind(); {
		case k == "Namespace":
			if n := str(o, "metadata", "name"); n != "adc-system" && n != "team-agents" {
				t.Errorf("Namespace %s rendered", n)
			}
		case k == "Harness" || k == "AgentTemplate":
			if ns != "team-agents" {
				t.Errorf("%s in %q", k, ns)
			}
		case k == "AppProject" || k == "Application" || str(o, "metadata", "name") == "adc-gitops-repo":
			if ns != "argocd" {
				t.Errorf("%s in %q", k, ns)
			}
		case k == "ClusterSecretStore":
		default:
			if ns != "adc-system" {
				t.Errorf("%s %s in %q", k, str(o, "metadata", "name"), ns)
			}
		}
	}
	if d := list(get(mustFind(t, objs, "AppProject", "adc"), "spec", "destinations")); str(d[1], "namespace") != "team-agents" {
		t.Errorf("AppProject destinations %v", d)
	}
}

// IT-HELM-10: the chart renders no DNS objects; the side DNS settings reach
// the console configuration (the generator annotates the routes).
func TestDNSSettings(t *testing.T) {
	dns := map[string]any{"provider": "external-dns", "zone": "shareplay.com"}
	objs := wantOK(t, nest("inbound.external.dns", dns))
	for _, o := range objs {
		if k := o.kind(); k == "DNSEndpoint" {
			t.Errorf("%s rendered", k)
		}
	}
	if str(consoleConfig(t, objs), "inbound", "external", "dns", "provider") != "external-dns" {
		t.Error("dns settings missing from adc-config")
	}
	if get(consoleConfig(t, wantOK(t)), "inbound", "external", "dns") != nil {
		t.Error("dns settings present although unset")
	}
	wantErr(t, "inbound.external.dns", nest("inbound.external.dns.provider", "route53"))
}

// Owner decision 2026-12-14 (review B7): the chart creates the console and
// runtime namespaces, kept on uninstall, with their extra labels; neither may
// be the release namespace; the proxy sub-chart follows namespaces.console.
func TestNamespaces(t *testing.T) {
	objs := wantOK(t, nest("namespaces.labels.console", map[string]string{"team": "a"}))
	for _, n := range []string{"adc-system", "adc-runtime"} {
		ns := mustFind(t, objs, "Namespace", n)
		if str(ns, "metadata", "annotations", "helm.sh/resource-policy") != "keep" {
			t.Errorf("Namespace %s not kept on uninstall", n)
		}
	}
	if str(mustFind(t, objs, "Namespace", "adc-runtime"), "metadata", "labels", "ate.dev/api-access") != "true" ||
		str(mustFind(t, objs, "Namespace", "adc-system"), "metadata", "labels", "team") != "a" {
		t.Error("namespace labels not rendered")
	}
	if str(mustFind(t, objs, "Deployment", "adc-inbound"), "metadata", "namespace") != "adc-system" {
		t.Error("proxy not in the console namespace")
	}
	objs = wantOK(t, nest("namespaces.console", "team-console"), nest("adc-inbound-proxy.namespace", "team-console"))
	for _, k := range []struct{ kind, name string }{{"Deployment", "adc-console"}, {"Deployment", "adc-inbound"}, {"Gateway", "adc-egress"}, {"Job", "adc-models-check"}} {
		if ns := str(mustFind(t, objs, k.kind, k.name), "metadata", "namespace"); ns != "team-console" {
			t.Errorf("%s %s in %q", k.kind, k.name, ns)
		}
	}
	if str(consoleConfig(t, objs), "consoleNamespace") != "team-console" {
		t.Error("consoleNamespace not in adc-config")
	}
	wantErr(t, "namespaces.console: \"default\" is the release namespace", nest("namespaces.console", "default"), nest("adc-inbound-proxy.namespace", "default"))
	wantErr(t, "namespaces.runtime: \"default\" is the release namespace", nest("namespaces.runtime", "default"))
	wantErr(t, "namespaces.runtime: must differ from namespaces.console", nest("namespaces.runtime", "adc-system"))
	wantErr(t, "adc-inbound-proxy.namespace: must equal namespaces.console", nest("namespaces.console", "team-console"))
}
