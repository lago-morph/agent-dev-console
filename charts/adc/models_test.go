package chart

import (
	"os"
	"testing"

	"sigs.k8s.io/yaml"

	"github.com/lago-morph/agent-dev-console/pkg/models"
	"github.com/lago-morph/agent-dev-console/pkg/storage/defaults"
)

func anthropic(fields ...map[string]any) string {
	l := make([]any, len(fields))
	for i := range fields {
		l[i] = fields[i]
	}
	return nest("models.providers.anthropic", map[string]any{"models": []string{"m"}, "fields": l})
}

// IT-HELM-16: the shipped values pass; invalid provider and field
// definitions fail naming the key.
func TestModelsSchema(t *testing.T) {
	objs := wantOK(t)
	cfg := consoleConfig(t, objs)
	if fs := list(get(cfg, "models", "providers", "anthropic", "fields")); len(fs) != 3 {
		t.Errorf("shipped anthropic fields %v", fs)
	}
	cases := map[string]struct{ values, want string }{
		"unknown provider":    {nest("models.providers.openai", map[string]any{"models": []string{"m"}}), "Additional property openai is not allowed"},
		"bedrock (post-MVP)":  {nest("models.providers.bedrock", map[string]any{"models": []string{"m"}}), "Additional property bedrock is not allowed"},
		"field without type":  {anthropic(map[string]any{"name": "x"}), "models.providers.anthropic.fields.0: type is required"},
		"unknown type":        {anthropic(map[string]any{"name": "x", "type": "float"}), "models.providers.anthropic.fields.0.type"},
		"enum without values": {anthropic(map[string]any{"name": "x", "type": "enum"}), "models.providers.anthropic.fields.0: values is required"},
		"values on a string":  {anthropic(map[string]any{"name": "x", "type": "string", "values": []string{"a"}}), "models.providers.anthropic.fields.0"},
		"required without default": {anthropic(map[string]any{"name": "x", "type": "string", "required": true}),
			"models.providers.anthropic.fields.0: default is required"},
		"duplicate model id": {nest("models.providers.anthropic.models", []string{"m", "m"}), "models.providers.anthropic.models"},
		"no models":          {nest("models.providers.anthropic.models", []string{}), "models.providers.anthropic.models"},
		"duplicate field": {anthropic(map[string]any{"name": "x", "type": "string"}, map[string]any{"name": "x", "type": "integer"}),
			`models.providers.anthropic.fields: field "x" is defined twice`},
		"collides with commonFields": {anthropic(map[string]any{"name": "stream", "type": "boolean"}),
			`models.providers.anthropic.fields: field "stream" is defined twice`},
		"unknown field key": {anthropic(map[string]any{"name": "x", "type": "string", "label": "X"}), "Additional property label is not allowed"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) { wantErr(t, c.want, c.values) })
	}
	wantOK(t, anthropic(map[string]any{"name": "region", "type": "string", "required": true, "default": "us-east-1"}))
}

// IT-HELM-17 (schema part): shipped flags; unknown kind, non-boolean flag,
// adminRelate and a missing kind fail naming the key.
func TestDefaultsSchema(t *testing.T) {
	cfg := consoleConfig(t, wantOK(t))
	for kind, edit := range map[string]bool{"model": true, "connection": true, "gitrepository": true, "credential": true, "endpoint": true, "worker": false, "prompt": false} {
		connect := kind == "credential" // docs/00 §30
		if get(cfg, "defaults", kind, "permissions", "adminEdit") != edit || get(cfg, "defaults", kind, "permissions", "adminConnect") != connect {
			t.Errorf("defaults.%s.permissions %v", kind, get(cfg, "defaults", kind, "permissions"))
		}
	}
	if get(cfg, "defaults", "endpoint", "internal") != true || get(cfg, "defaults", "endpoint", "external") != false {
		t.Errorf("defaults.endpoint %v", get(cfg, "defaults", "endpoint"))
	}
	wantErr(t, "Additional property widget is not allowed", nest("defaults.widget", map[string]any{"permissions": map[string]any{"adminEdit": true, "adminConnect": false}}))
	wantErr(t, "defaults.model.permissions.adminEdit", nest("defaults.model.permissions.adminEdit", "yes"))
	wantErr(t, "defaults.endpoint.permissions.adminRelate: withdrawn key", nest("defaults.endpoint.permissions.adminRelate", true))
	wantErr(t, "defaults.gitrepository.cloneInstructions: withdrawn key; replacement: gitRepositories.cloneRoot", nest("defaults.gitrepository.cloneInstructions", map[string]any{"directory": "/x"}))
	wantErr(t, "defaults: endpoint is required", nest("defaults.endpoint", nil))
	wantErr(t, "defaults.endpoint.internal", nest("defaults.endpoint.internal", "yes"))
}

// The shipped values are accepted by the code that reads them at start-up
// (pkg/models, pkg/storage/defaults), so chart and console agree.
func TestShippedValuesParse(t *testing.T) {
	b, err := os.ReadFile("values.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Models   models.Values  `json:"models"`
		Defaults map[string]any `json:"defaults"`
	}
	if err := yaml.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	cat, err := models.NewModelCatalog(v.Models)
	if err != nil {
		t.Fatalf("NewModelCatalog: %v", err)
	}
	if p := cat.Providers(); len(p) != 1 || p[0].Name != "anthropic" || len(p[0].Models) != 4 || len(p[0].Fields) != 5 {
		t.Errorf("catalogue %+v", p)
	}
	if _, err := defaults.Parse(v.Defaults); err != nil {
		t.Fatalf("defaults.Parse: %v", err)
	}
}
