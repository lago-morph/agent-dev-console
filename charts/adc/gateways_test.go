package chart

import (
	"os"
	"slices"
	"strings"
	"testing"

	"sigs.k8s.io/yaml"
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

// Owner B7 (docs/00 §26.2 item 7; docs/04 §9.1): the shipped default of the
// adc-edge listener is port 80, where the platform's tunnel forwards
// (platform/tunnel/settings.sh EDGE_ORIGIN).
func TestEdgeDefaultPort(t *testing.T) {
	b, err := os.ReadFile("values.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Ingress struct {
			Gateway struct {
				ListenerPort int `json:"listenerPort"`
			} `json:"gateway"`
		} `json:"ingress"`
	}
	if err := yaml.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	if v.Ingress.Gateway.ListenerPort != 80 {
		t.Errorf("ingress.gateway.listenerPort default %d, want 80", v.Ingress.Gateway.ListenerPort)
	}
	tun, err := os.ReadFile("../../platform/tunnel/settings.sh")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(strings.Split(string(tun), "\n"), `EDGE_ORIGIN="http://adc-edge.${CONSOLE_NS}.svc.cluster.local:80"`) {
		t.Error("platform tunnel origin is not adc-edge port 80")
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
// everything else in the release namespace (ArgoCD objects in its own
// namespace); the only Namespace object is the runtime namespace.
func TestNamespacesPlacement(t *testing.T) {
	objs := wantOK(t, nest("namespaces.runtime", "team-agents"))
	for _, o := range objs {
		ns := str(o, "metadata", "namespace")
		switch k := o.kind(); {
		case k == "Namespace":
			if n := str(o, "metadata", "name"); n != "team-agents" {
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

// Owner decision 2026-12-14 (review B7): the chart creates the runtime
// namespace, kept on uninstall, with its extra labels; the console namespace is
// the release namespace (helm --create-namespace), so the chart renders no
// Namespace for it; the runtime namespace must differ from it.
func TestNamespaces(t *testing.T) {
	objs := wantOK(t)
	ns := mustFind(t, objs, "Namespace", "adc-runtime")
	if str(ns, "metadata", "annotations", "helm.sh/resource-policy") != "keep" {
		t.Error("runtime Namespace not kept on uninstall")
	}
	if str(ns, "metadata", "labels", "ate.dev/api-access") != "true" {
		t.Error("runtime namespace label not rendered")
	}
	for _, o := range objs {
		if o.kind() == "Namespace" && str(o, "metadata", "name") != "adc-runtime" {
			t.Errorf("Namespace %s rendered", str(o, "metadata", "name"))
		}
	}
	if str(mustFind(t, objs, "Deployment", "adc-inbound"), "metadata", "namespace") != "adc-system" {
		t.Error("proxy not in the release namespace")
	}
	wantErr(t, "namespaces.runtime: must differ from the console namespace", nest("namespaces.runtime", "adc-system"))
}

// adc-eye.11 (docs/04 §9.1, §9.3): ingress.profile gateway | none, with
// cloudflare-tunnel a deprecated alias of gateway that renders the same.
func TestEdgeProfile(t *testing.T) {
	gw := wantOK(t, nest("ingress.profile", "gateway"))
	alias := wantOK(t, nest("ingress.profile", "cloudflare-tunnel"))
	if len(gw) != len(alias) {
		t.Fatalf("alias renders %d objects, gateway %d", len(alias), len(gw))
	}
	for _, objs := range [][]object{gw, alias} {
		mustFind(t, objs, "Gateway", "adc-edge")
		mustFind(t, objs, "HTTPRoute", "adc-console")
	}
	none := wantOK(t, nest("ingress.profile", "none"))
	if find(none, "Gateway", "adc-edge") != nil || find(none, "HTTPRoute", "adc-console") != nil {
		t.Error("edge rendered with ingress.profile none")
	}
	wantErr(t, "ingress.profile", nest("ingress.profile", "aws-apigw-agentgateway"))
}

// adc-eye.11: gatewayClassName of the chart-rendered edge and side Gateways,
// default agentgateway.
func TestGatewayClassName(t *testing.T) {
	objs := wantOK(t)
	for _, n := range []string{"adc-edge", "adc-internal"} {
		if c := str(mustFind(t, objs, "Gateway", n), "spec", "gatewayClassName"); c != "agentgateway" {
			t.Errorf("%s class %q", n, c)
		}
	}
	objs = wantOK(t, nest("ingress.gateway.gatewayClassName", "edge-class"),
		nest("inbound.internal.ingress.gateway.gatewayClassName", "internal-class"))
	if c := str(mustFind(t, objs, "Gateway", "adc-edge"), "spec", "gatewayClassName"); c != "edge-class" {
		t.Errorf("adc-edge class %q", c)
	}
	if c := str(mustFind(t, objs, "Gateway", "adc-internal"), "spec", "gatewayClassName"); c != "internal-class" {
		t.Errorf("adc-internal class %q", c)
	}
	for _, n := range []string{"adc-egress", "adc-ingress"} {
		if c := str(mustFind(t, objs, "Gateway", n), "spec", "gatewayClassName"); c != "agentgateway" {
			t.Errorf("%s class %q", n, c)
		}
	}
}

// adc-eye.11 (docs/04 §3.16): with ingress.gateway.create false the chart
// renders no edge Gateway, and the console route attaches to the platform's
// Gateway (name, namespace, sectionName).
func TestConsoleRouteOnPlatformGateway(t *testing.T) {
	byo := map[string]any{"create": false, "name": "public", "namespace": "edge", "sectionName": "https"}
	objs := wantOK(t, nest("ingress.gateway", byo), nest("inbound.external.ingress", map[string]any{"create": false, "gateway": map[string]any{"name": "public", "namespace": "edge"}}))
	if find(objs, "Gateway", "adc-edge") != nil || find(objs, "Gateway", "public") != nil {
		t.Error("edge Gateway rendered with create false")
	}
	r := mustFind(t, objs, "HTTPRoute", "adc-console")
	p := list(get(r, "spec", "parentRefs"))[0].(map[string]any)
	if len(p) != 3 || str(p, "name") != "public" || str(p, "namespace") != "edge" || str(p, "sectionName") != "https" {
		t.Errorf("console route parent %v", p)
	}
	if h := list(get(r, "spec", "hostnames")); !slices.Equal(h, []any{"adc.shareplay.com"}) {
		t.Errorf("console route hostnames %v", h)
	}
	if str(consoleConfig(t, objs), "inbound", "external", "ingress", "gateway", "namespace") != "edge" {
		t.Error("side Gateway namespace missing from adc-config")
	}
	// Without namespace and sectionName: the release namespace, every listener.
	objs = wantOK(t, nest("ingress.gateway", map[string]any{"create": false, "name": "public"}))
	p = list(get(mustFind(t, objs, "HTTPRoute", "adc-console"), "spec", "parentRefs"))[0].(map[string]any)
	if len(p) != 1 || str(p, "name") != "public" {
		t.Errorf("console route parent %v", p)
	}
	// namespace and sectionName name a platform Gateway only.
	wantErr(t, "ingress.gateway.namespace: only with ingress.gateway.create false", nest("ingress.gateway.namespace", "edge"))
	wantErr(t, "ingress.gateway.sectionName: only with ingress.gateway.create false", nest("ingress.gateway.sectionName", "http"))
	wantErr(t, "inbound.internal.ingress.gateway.namespace: only with inbound.internal.ingress.create false",
		nest("inbound.internal.ingress.gateway.namespace", "edge"))
	wantOK(t, nest("inbound.internal.ingress.gateway.namespace", "adc-system"))
}

// adc-eye.11 (docs/06 §6.2, A-13): the shipped values carry no
// inbound.<side>.ingress, so a side without one gets no generated route.
func TestNoSideIngressByDefault(t *testing.T) {
	b, err := os.ReadFile("values.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Inbound map[string]map[string]any `json:"inbound"`
	}
	if err := yaml.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	for _, side := range []string{"internal", "external"} {
		if _, ok := v.Inbound[side]["ingress"]; ok {
			t.Errorf("values.yaml sets inbound.%s.ingress", side)
		}
	}
}

// Release 0.2 security check (adc-eye.5.3, adc-eye.11): without
// inbound.<side>.ingress (the shipped default) the chart renders no side
// Gateway and hands the console no side ingress, so the generator emits no
// side route: only the edge, egress and kagent ingress Gateways exist.
func TestNoSideExposureWithoutIngress(t *testing.T) {
	objs := wantOK(t, nest("inbound.internal.ingress", nil), nest("inbound.external.ingress", nil))
	for _, o := range objs {
		if o.kind() != "Gateway" {
			continue
		}
		if n := str(o, "metadata", "name"); n != "adc-edge" && n != "adc-egress" && n != "adc-ingress" {
			t.Errorf("Gateway %s rendered without a side ingress", n)
		}
	}
	cfg := consoleConfig(t, objs)
	for _, side := range []string{"internal", "external"} {
		if v := get(cfg, "inbound", side, "ingress"); v != nil {
			t.Errorf("adc-config inbound.%s.ingress = %v", side, v)
		}
	}
}
