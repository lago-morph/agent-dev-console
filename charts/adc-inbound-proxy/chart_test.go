// Package chart holds the render test of the adc-inbound-proxy sub-chart. It
// runs helm from PATH and is skipped where helm is not installed (the PR gate
// runs Go tests in the Go image; `make chart-lint` lints the chart there).
package chart

import (
	"bytes"
	"os/exec"
	"strings"
	"testing"

	"sigs.k8s.io/yaml"
)

type object struct {
	Kind     string `json:"kind"`
	Metadata struct {
		Name   string            `json:"name"`
		Labels map[string]string `json:"labels"`
	} `json:"metadata"`
	Spec  map[string]any `json:"spec"`
	Rules []struct {
		Resources     []string `json:"resources"`
		ResourceNames []string `json:"resourceNames"`
		Verbs         []string `json:"verbs"`
	} `json:"rules"`
}

func render(t *testing.T, args ...string) ([]object, error) {
	t.Helper()
	helm, err := exec.LookPath("helm")
	if err != nil {
		t.Skip("helm not installed")
	}
	cmd := exec.Command(helm, append([]string{"template", "t", ".", "-n", "adc-system", "--set", "telemetry.otlpEndpoint=http://otel:4317"}, args...)...)
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err := cmd.Run(); err != nil {
		return nil, &renderError{stderr.String()}
	}
	var objs []object
	for _, doc := range strings.Split(out.String(), "\n---\n") {
		var o object
		if err := yaml.Unmarshal([]byte(doc), &o); err != nil {
			t.Fatal(err)
		}
		if o.Kind != "" {
			objs = append(objs, o)
		}
	}
	return objs, nil
}

type renderError struct{ msg string }

func (e *renderError) Error() string { return e.msg }

func find(objs []object, kind, name string) *object {
	for i := range objs {
		if objs[i].Kind == kind && objs[i].Metadata.Name == name {
			return &objs[i]
		}
	}
	return nil
}

func ports(o *object) map[string]float64 {
	out := map[string]float64{}
	for _, p := range o.Spec["ports"].([]any) {
		m := p.(map[string]any)
		out[m["name"].(string)] = m["port"].(float64)
	}
	return out
}

func TestChartRender(t *testing.T) {
	objs, err := render(t)
	if err != nil {
		t.Fatal(err)
	}
	svc, dep := find(objs, "Service", "adc-inbound"), find(objs, "Deployment", "adc-inbound")
	if svc == nil || dep == nil || find(objs, "ServiceAccount", "adc-inbound-proxy") == nil || find(objs, "ExternalSecret", "adc-inbound-identity-key") == nil {
		t.Fatalf("missing objects: %+v", objs)
	}
	if p := ports(svc); p["internal"] != 8080 || p["external"] != 8081 || p["ops"] != 9090 || len(p) != 3 {
		t.Errorf("service ports %v", p)
	}
	if dep.Metadata.Labels["app.kubernetes.io/name"] != "adc-inbound-proxy" {
		t.Errorf("deployment labels %v", dep.Metadata.Labels)
	}
	tpl := dep.Spec["template"].(map[string]any)["metadata"].(map[string]any)["labels"].(map[string]any)
	if tpl["app.kubernetes.io/name"] != "adc-inbound-proxy" {
		t.Errorf("pod labels %v", tpl)
	}
	// SSE streaming flags (adc-vg1.6, adc-vg1.9).
	args := map[string]bool{}
	for _, a := range dep.Spec["template"].(map[string]any)["spec"].(map[string]any)["containers"].([]any)[0].(map[string]any)["args"].([]any) {
		args[a.(string)] = true
	}
	if !args["-stream-idle-timeout=300s"] || !args["-stream-keepalive-interval=30s"] {
		t.Errorf("streaming args missing: %v", args)
	}
	role := find(objs, "Role", "adc-inbound-proxy")
	if role == nil || len(role.Rules) != 2 {
		t.Fatalf("role %+v", role)
	}
	for _, r := range role.Rules {
		if strings.Join(r.Verbs, ",") != "get,list,watch" {
			t.Errorf("verbs %v", r.Verbs)
		}
		if r.Resources[0] == "configmaps" && strings.Join(r.ResourceNames, ",") != "adc-inbound-routes" {
			t.Errorf("configmap rule not restricted: %v", r.ResourceNames)
		}
	}

	// Two instances, one side each.
	objs, err = render(t, "--set-json", `instances=[{"name":"adc-inbound-internal","sides":["internal"],"ports":{"internal":8080,"ops":9090}},{"name":"adc-inbound-external","sides":["external"],"ports":{"external":8081,"ops":9090}}]`)
	if err != nil {
		t.Fatal(err)
	}
	in, ex := find(objs, "Service", "adc-inbound-internal"), find(objs, "Service", "adc-inbound-external")
	if in == nil || ex == nil {
		t.Fatal("two-instance services missing")
	}
	if p := ports(in); p["internal"] != 8080 || len(p) != 2 {
		t.Errorf("internal ports %v", p)
	}
	if p := ports(ex); p["external"] != 8081 || len(p) != 2 {
		t.Errorf("external ports %v", p)
	}

	// Invalid layouts fail.
	for _, bad := range []string{
		`instances=[{"name":"a","sides":["internal"],"ports":{"internal":1}},{"name":"b","sides":["internal"],"ports":{"internal":2}}]`,
		`instances=[{"name":"a","sides":["both"],"ports":{}}]`,
		`instances=[{"name":"a","sides":["internal"],"ports":{}}]`,
		`instances=[]`,
	} {
		if _, err := render(t, "--set-json", bad); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}
