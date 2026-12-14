package chart

import (
	"slices"
	"testing"
)

func servicePorts(t *testing.T, s object) map[string]float64 {
	t.Helper()
	out := map[string]float64{}
	for _, p := range list(get(s, "spec", "ports")) {
		out[str(p, "name")] = get(p, "port").(float64)
	}
	return out
}

func proxyInstances(v ...map[string]any) string {
	l := make([]any, len(v))
	for i := range v {
		l[i] = v[i]
	}
	return nest("adc-inbound-proxy.instances", l)
}

// IT-HELM-11: one instance adc-inbound by default: Deployment + Service with
// three ports, ServiceAccount adc-inbound-proxy, telemetry endpoint set; the
// console configuration names the instance.
func TestProxyDefaultInstance(t *testing.T) {
	objs := wantOK(t)
	d := mustFind(t, objs, "Deployment", "adc-inbound")
	if str(d, "metadata", "namespace") != "adc-system" || get(d, "spec", "replicas") != float64(2) ||
		str(d, "spec", "template", "spec", "serviceAccountName") != "adc-inbound-proxy" ||
		str(d, "spec", "template", "metadata", "labels", "app.kubernetes.io/name") != "adc-inbound-proxy" {
		t.Errorf("Deployment adc-inbound %v", d["spec"])
	}
	if p := servicePorts(t, mustFind(t, objs, "Service", "adc-inbound")); p["internal"] != 8080 || p["external"] != 8081 || p["ops"] != 9090 || len(p) != 3 {
		t.Errorf("Service adc-inbound ports %v", p)
	}
	mustFind(t, objs, "ServiceAccount", "adc-inbound-proxy")
	var env []any
	for _, c := range list(get(d, "spec", "template", "spec", "containers")) {
		env = append(env, list(get(c, "env"))...)
		env = append(env, list(get(c, "args"))...)
	}
	found := false
	for _, e := range env {
		if str(e, "value") == "http://otel-collector.observability.svc:4317" || e == "-otlp-endpoint=http://otel-collector.observability.svc:4317" {
			found = true
		}
	}
	if !found {
		t.Errorf("telemetry endpoint not passed to the proxy: %v", env)
	}
	cfg := consoleConfig(t, objs)
	inst := list(get(cfg, "inbound", "proxy", "instances"))
	if len(inst) != 1 || str(inst[0], "name") != "adc-inbound" || str(cfg, "inbound", "proxy", "routesConfigMap") != "adc-inbound-routes" {
		t.Errorf("adc-config inbound.proxy %v", get(cfg, "inbound", "proxy"))
	}
	objs = wantOK(t, nest("adc-inbound-proxy.enabled", false))
	if find(objs, "Deployment", "adc-inbound") != nil {
		t.Error("proxy rendered although disabled")
	}
}

// IT-HELM-12 (render part): two instances, one per side, each with its side
// port and ops; one shared ServiceAccount.
func TestProxyTwoInstances(t *testing.T) {
	objs := wantOK(t, proxyInstances(
		map[string]any{"name": "adc-inbound-internal", "sides": []string{"internal"}, "replicas": 2, "ports": map[string]any{"internal": 8080, "ops": 9090}},
		map[string]any{"name": "adc-inbound-external", "sides": []string{"external"}, "replicas": 2, "ports": map[string]any{"external": 8081, "ops": 9090}},
	))
	for name, want := range map[string][]string{"adc-inbound-internal": {"internal", "ops"}, "adc-inbound-external": {"external", "ops"}} {
		mustFind(t, objs, "Deployment", name)
		var got []string
		for p := range servicePorts(t, mustFind(t, objs, "Service", name)) {
			got = append(got, p)
		}
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("Service %s ports %v, want %v", name, got, want)
		}
	}
	n := 0
	for _, o := range objs {
		if o.kind() == "ServiceAccount" && str(o, "metadata", "name") == "adc-inbound-proxy" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("%d ServiceAccounts adc-inbound-proxy", n)
	}
}

// IT-HELM-13 (schema part): invalid instance lists fail naming the key.
func TestProxyInstanceValidation(t *testing.T) {
	both := map[string]any{"name": "a", "sides": []string{"internal", "external"}, "ports": map[string]any{"internal": 8080, "external": 8081}}
	cases := map[string]struct {
		values, want string
	}{
		"empty": {nest("adc-inbound-proxy.instances", []any{}), "adc-inbound-proxy.instances"},
		"three": {proxyInstances(both, both, both), "adc-inbound-proxy.instances"},
		"served twice": {proxyInstances(both, map[string]any{"name": "b", "sides": []string{"external"}, "ports": map[string]any{"external": 8082}}),
			"side external is served by more than one instance"},
		"side served by none": {proxyInstances(map[string]any{"name": "a", "sides": []string{"internal"}, "ports": map[string]any{"internal": 8080}}),
			"adc-inbound-proxy.instances: no instance serves side external"},
		"missing port": {proxyInstances(map[string]any{"name": "a", "sides": []string{"internal", "external"}, "ports": map[string]any{"internal": 8080}}),
			"instances[a].ports.external is missing"},
		"duplicate name": {proxyInstances(
			map[string]any{"name": "a", "sides": []string{"internal"}, "ports": map[string]any{"internal": 8080}},
			map[string]any{"name": "a", "sides": []string{"external"}, "ports": map[string]any{"external": 8081}}),
			"adc-inbound-proxy.instances[1].name: \"a\" is used twice"},
		"bad name": {proxyInstances(map[string]any{"name": "A_b", "sides": []string{"internal", "external"}, "ports": map[string]any{"internal": 8080, "external": 8081}}),
			"adc-inbound-proxy.instances.0.name"},
		"no sides": {proxyInstances(map[string]any{"name": "a", "sides": []string{}, "ports": map[string]any{}}), "adc-inbound-proxy.instances.0.sides"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) { wantErr(t, c.want, c.values) })
	}
	// A served side without a baseUrl.
	wantErr(t, "adc-inbound-proxy.instances[0].sides: side internal has no inbound.internal.baseUrl", nest("inbound.internal", map[string]any{"baseUrl": "", "ingress": nil}))
}

// externalOnly: one proxy instance serving the external side only, for
// values without an internal baseUrl.
var externalOnly = proxyInstances(map[string]any{"name": "adc-inbound", "sides": []string{"external"}, "ports": map[string]any{"external": 8081, "ops": 9090}})
