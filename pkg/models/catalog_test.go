package models_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/yaml"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
	"github.com/lago-morph/agent-dev-console/pkg/models"
)

// shippedValues is the MVP models block of docs/04 §9.1 / docs/05 §3.2.1
// (Anthropic only, docs/00 §21.7, §21.8).
const shippedValues = `
commonFields:
- {name: stream,            type: boolean, default: true}
- {name: defaultHeaders,    type: json}
- {name: tls.disableVerify, type: boolean, default: false}
providers:
  anthropic:
    models: [claude-haiku-5-5, claude-sonnet-5-5, claude-opus-5-5, claude-fable-5-2]
    fields:
    - {name: maxTokens,     type: integer}
    - {name: temperature,   type: decimal}
    - {name: topP,          type: decimal}
    - {name: topK,          type: integer}
    - {name: promptCaching, type: boolean, default: false}
    - {name: cacheTTL,      type: enum, values: ["5m", "1h"], default: "5m"}
`

func parse(t *testing.T, s string) models.Values {
	t.Helper()
	var v models.Values
	if err := yaml.Unmarshal([]byte(s), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func newCatalog(t *testing.T, s string) models.ModelCatalog {
	t.Helper()
	c, err := models.NewModelCatalog(parse(t, s))
	if err != nil {
		t.Fatalf("NewModelCatalog: %v", err)
	}
	return c
}

// IT-MCAT-01.
func TestProviders(t *testing.T) {
	c := newCatalog(t, shippedValues)
	got := c.Providers()
	if len(got) != 1 || got[0].Name != "anthropic" {
		t.Fatalf("providers = %+v", got)
	}
	wantModels := []string{"claude-haiku-5-5", "claude-sonnet-5-5", "claude-opus-5-5", "claude-fable-5-2"}
	if !reflect.DeepEqual(got[0].Models, wantModels) {
		t.Errorf("models = %v, want %v", got[0].Models, wantModels)
	}
	var names []string
	for _, f := range got[0].Fields {
		names = append(names, f.Name)
	}
	wantNames := []string{"maxTokens", "temperature", "topP", "topK", "promptCaching", "cacheTTL", "stream", "defaultHeaders", "tls.disableVerify"}
	if !reflect.DeepEqual(names, wantNames) {
		t.Errorf("fields = %v, want %v", names, wantNames)
	}
	cache := got[0].Fields[5]
	if cache.Type != models.FieldTypeEnum || !reflect.DeepEqual(cache.Values, []string{"5m", "1h"}) || cache.Default != "5m" {
		t.Errorf("cacheTTL = %+v", cache)
	}
	if got[0].Fields[0].Default != nil {
		t.Errorf("maxTokens has a default: %v", got[0].Fields[0].Default)
	}

	// A field removed from the values is not listed.
	c2 := newCatalog(t, strings.Replace(shippedValues, "    - {name: topK,          type: integer}\n", "", 1))
	for _, f := range c2.Providers()[0].Fields {
		if f.Name == "topK" {
			t.Error("removed field topK is listed")
		}
	}

	// Copies: mutating a result does not change later results (IT-MCAT-05).
	got[0].Models[0] = "x"
	got[0].Fields[5].Values[0] = "x"
	again := c.Providers()
	if again[0].Models[0] != "claude-haiku-5-5" || again[0].Fields[5].Values[0] != "5m" {
		t.Error("Providers returned shared slices")
	}
}

func fieldsOf(t *testing.T, s string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func wantCode(t *testing.T, name string, err error, code, path string) {
	t.Helper()
	if code == "" {
		if err != nil {
			t.Errorf("%s: unexpected error %v", name, err)
		}
		return
	}
	var v *errs.ValidationError
	if !errors.As(err, &v) {
		t.Errorf("%s: error %v, want *errs.ValidationError", name, err)
		return
	}
	for _, f := range v.Fields {
		if f.Code == code && f.Path == path {
			return
		}
	}
	t.Errorf("%s: fields %+v, want %s at %s", name, v.Fields, code, path)
}

// IT-MCAT-02 (MVP cases, docs/10 §6.1).
func TestCheck(t *testing.T) {
	c := newCatalog(t, shippedValues)
	const m = "claude-haiku-5-5"
	for _, tc := range []struct {
		name, provider, model, fields, code, path string
	}{
		{"listed model with maxTokens", "anthropic", m, `{"maxTokens":1024}`, "", ""},
		{"cacheTTL 1h", "anthropic", m, `{"cacheTTL":"1h"}`, "", ""},
		{"no fields", "anthropic", m, `{}`, "", ""},
		{"common field", "anthropic", m, `{"stream":false,"tls.disableVerify":true}`, "", ""},
		{"unlisted model", "anthropic", "claude-unknown", `{}`, errs.CodeModelNotAvailable, "spec.modelId"},
		{"cacheTTL 2h", "anthropic", m, `{"cacheTTL":"2h"}`, errs.CodeFieldNotAvailable, "spec.fields.cacheTTL"},
		{"provider not configured", "openai", "stub-o1", `{}`, errs.CodeModelNotAvailable, "spec.provider"},
		{"field of another provider", "anthropic", m, `{"reasoningEffort":"high"}`, errs.CodeFieldNotAvailable, "spec.fields.reasoningEffort"},
		{"wrong type", "anthropic", m, `{"maxTokens":"x"}`, errs.CodeFieldNotAvailable, "spec.fields.maxTokens"},
	} {
		wantCode(t, tc.name, c.Check(tc.provider, tc.model, fieldsOf(t, tc.fields)), tc.code, tc.path)
	}

	// A field removed from the configuration.
	c2 := newCatalog(t, strings.Replace(shippedValues, "    - {name: topK,          type: integer}\n", "", 1))
	wantCode(t, "removed field", c2.Check("anthropic", m, fieldsOf(t, `{"topK":5}`)), errs.CodeFieldNotAvailable, "spec.fields.topK")
}

// IT-MCAT-07.
func TestFieldTypes(t *testing.T) {
	c := newCatalog(t, `
providers:
  anthropic:
    models: [m]
    fields:
    - {name: s, type: string}
    - {name: i, type: integer}
    - {name: d, type: decimal}
    - {name: b, type: boolean}
    - {name: e, type: enum, values: ["x", "y"]}
    - {name: j, type: json}
`)
	for _, tc := range []struct {
		field, value string
		ok           bool
	}{
		{"s", `"text"`, true}, {"s", `1`, false},
		{"i", `8192`, true}, {"i", `-3`, true}, {"i", `1.5`, false}, {"i", `"1"`, false},
		{"d", `"0.2"`, true}, {"d", `"1"`, true}, {"d", `"-0.5"`, true}, {"d", `0.2`, false}, {"d", `"abc"`, false}, {"d", `"1e3"`, false},
		{"b", `true`, true}, {"b", `"true"`, false},
		{"e", `"y"`, true}, {"e", `"z"`, false}, {"e", `1`, false},
		{"j", `{"X-A":"1"}`, true}, {"j", `[1]`, false}, {"j", `"{}"`, false},
	} {
		code := errs.CodeFieldNotAvailable
		if tc.ok {
			code = ""
		}
		err := c.Check("anthropic", "m", fieldsOf(t, `{"`+tc.field+`":`+tc.value+`}`))
		wantCode(t, tc.field+"="+tc.value, err, code, "spec.fields."+tc.field)
	}
	// json.Number input (a decoder with UseNumber).
	if err := c.Check("anthropic", "m", map[string]any{"i": json.Number("12")}); err != nil {
		t.Errorf("json.Number integer: %v", err)
	}
}

func TestCheckRequiredField(t *testing.T) {
	c := newCatalog(t, `
providers:
  anthropic:
    models: [m]
    fields:
    - {name: region, type: string, required: true, default: us-east-1}
`)
	wantCode(t, "required missing", c.Check("anthropic", "m", map[string]any{}), errs.CodeFieldNotAvailable, "spec.fields.region")
	wantCode(t, "required set", c.Check("anthropic", "m", map[string]any{"region": "eu-west-1"}), "", "")
	// Providers reports it (E45, OpenAPI ModelFieldDef.required).
	if f := c.Providers()[0].Fields[0]; !f.Required || f.Name != "region" {
		t.Errorf("Providers field = %+v, want region required", f)
	}
}

// IT-MCAT-04.
func TestNewModelCatalogRejects(t *testing.T) {
	for _, tc := range []struct{ name, values, key string }{
		{"provider other than the three", "providers:\n  azure: {models: [m]}\n", "models.providers.azure"},
		{"bedrock in the MVP", "providers:\n  bedrock: {models: [m]}\n", "models.providers.bedrock"},
		{"openai in the MVP", "providers:\n  openai: {models: [m]}\n", "models.providers.openai"},
		{"field without type", "providers:\n  anthropic: {models: [m], fields: [{name: a}]}\n", "models.providers.anthropic.fields[0].type"},
		{"unknown type", "providers:\n  anthropic: {models: [m], fields: [{name: a, type: float}]}\n", "models.providers.anthropic.fields[0].type"},
		{"enum without values", "providers:\n  anthropic: {models: [m], fields: [{name: a, type: enum}]}\n", "models.providers.anthropic.fields[0].values"},
		{"default not matching type", "providers:\n  anthropic: {models: [m], fields: [{name: a, type: integer, default: x}]}\n", "models.providers.anthropic.fields[0].default"},
		{"enum default not in values", "providers:\n  anthropic: {models: [m], fields: [{name: a, type: enum, values: [x], default: y}]}\n", "models.providers.anthropic.fields[0].default"},
		{"required without default", "providers:\n  anthropic: {models: [m], fields: [{name: a, type: string, required: true}]}\n", "models.providers.anthropic.fields[0].default"},
		{"common field without type", "commonFields: [{name: a}]\nproviders:\n  anthropic: {models: [m]}\n", "models.commonFields[0].type"},
		{"field defined twice", "commonFields: [{name: a, type: string}]\nproviders:\n  anthropic: {models: [m], fields: [{name: a, type: string}]}\n", "models.providers.anthropic.fields"},
	} {
		_, err := models.NewModelCatalog(parse(t, tc.values))
		if err == nil || !strings.Contains(err.Error(), tc.key) {
			t.Errorf("%s: error %v, want one naming %s", tc.name, err, tc.key)
		}
	}
}

func model(name, provider, modelID string, fields map[string]string) v1alpha1.Model {
	m := v1alpha1.Model{ObjectMeta: metav1.ObjectMeta{Name: name}}
	m.Spec.Provider = v1alpha1.ModelProvider(provider)
	m.Spec.ModelID = modelID
	if fields != nil {
		m.Spec.Fields = map[string]apiextensionsv1.JSON{}
		for k, v := range fields {
			m.Spec.Fields[k] = apiextensionsv1.JSON{Raw: []byte(v)}
		}
	}
	return m
}

// The pre-upgrade check (docs/05 §3.2.1, A-42; docs/10 §6.1 C9 row).
func TestRemoved(t *testing.T) {
	cur := newCatalog(t, shippedValues)
	next := newCatalog(t, `
commonFields:
- {name: stream, type: boolean}
providers:
  anthropic:
    models: [claude-sonnet-5-5]
    fields:
    - {name: maxTokens, type: integer}
    - {name: cacheTTL,  type: enum, values: ["5m"]}
`)
	ms := []v1alpha1.Model{
		model("alpha", "anthropic", "claude-haiku-5-5", map[string]string{"cacheTTL": `"1h"`, "topK": `5`, "maxTokens": `10`}),
		model("beta", "anthropic", "claude-sonnet-5-5", map[string]string{"cacheTTL": `"5m"`, "stream": `true`}),
		model("gamma", "openai", "gpt", nil),
	}
	got := cur.Removed(next, ms)
	want := []models.Violation{
		{Kind: "Model", Object: "alpha", What: "model id anthropic/claude-haiku-5-5"},
		{Kind: "Model", Object: "alpha", What: `value "1h" of field anthropic.cacheTTL`},
		{Kind: "Model", Object: "alpha", What: "field anthropic.topK"},
		{Kind: "Model", Object: "gamma", What: "provider openai"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Removed =\n%v\nwant\n%v", got, want)
	}
	if v := cur.Removed(cur, ms[:2]); len(v) != 0 {
		t.Errorf("Removed(same catalogue) = %v, want none", v)
	}
}
