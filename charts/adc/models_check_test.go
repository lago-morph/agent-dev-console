package chart

import (
	"slices"
	"testing"
)

// docs/04 §3.16, §7.5: the pre-upgrade hook adc-models-check: hook
// annotations and weights (RBAC and the new configuration before the Job),
// read access to ConfigMaps of the release namespace only, Job arguments.
func TestModelsCheckHook(t *testing.T) {
	objs := wantOK(t)
	weights := map[string]string{}
	for _, n := range []struct{ kind, name string }{
		{"ServiceAccount", "adc-models-check"}, {"Role", "adc-models-check"}, {"RoleBinding", "adc-models-check"},
		{"ConfigMap", "adc-models-check-next"}, {"Job", "adc-models-check"},
	} {
		o := mustFind(t, objs, n.kind, n.name)
		if str(o, "metadata", "annotations", "helm.sh/hook") != "pre-upgrade" || str(o, "metadata", "namespace") != "adc-system" ||
			str(o, "metadata", "annotations", "helm.sh/hook-delete-policy") != "before-hook-creation,hook-succeeded" {
			t.Errorf("%s %s metadata %v", n.kind, n.name, o["metadata"])
		}
		weights[n.kind] = str(o, "metadata", "annotations", "helm.sh/hook-weight")
	}
	if weights["Job"] != "0" || weights["Role"] != "-10" || weights["ConfigMap"] != "-10" {
		t.Errorf("hook weights %v", weights)
	}
	rules := list(get(mustFind(t, objs, "Role", "adc-models-check"), "rules"))
	if len(rules) != 1 || !slices.Equal(list(get(rules[0], "resources")), []any{"configmaps"}) || !slices.Equal(list(get(rules[0], "verbs")), []any{"get", "list"}) {
		t.Errorf("Role adc-models-check rules %v", rules)
	}
	job := mustFind(t, objs, "Job", "adc-models-check")
	spec := get(job, "spec", "template", "spec")
	c := list(get(spec, "containers"))[0]
	if str(spec, "serviceAccountName") != "adc-models-check" || str(c, "image") != "adc-console:0.0.0" || get(job, "spec", "backoffLimit") != float64(0) {
		t.Errorf("Job %v", job["spec"])
	}
	want := []any{"models-check", "--current=/etc/adc/current/values.yaml", "--next=/etc/adc/next/values.yaml", "--namespace=adc-system"}
	if !slices.Equal(list(get(c, "args")), want) {
		t.Errorf("Job args %v", get(c, "args"))
	}
	var cms []string
	for _, v := range list(get(spec, "volumes")) {
		cms = append(cms, str(v, "configMap", "name"))
	}
	if !slices.Equal(cms, []string{"adc-config", "adc-models-check-next"}) {
		t.Errorf("Job volumes %v", cms)
	}
	// The new configuration is the rendered one (here with a reduced catalogue).
	objs = wantOK(t, nest("models.providers.anthropic.models", []string{"claude-opus-5-5"}))
	next := mustFind(t, objs, "ConfigMap", "adc-models-check-next")
	if str(next, "data", "values.yaml") != str(mustFind(t, objs, "ConfigMap", "adc-config"), "data", "values.yaml") {
		t.Error("hook ConfigMap differs from adc-config of the same render")
	}
}
