package agent

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
	"github.com/lago-morph/agent-dev-console/pkg/manifest"
	"github.com/lago-morph/agent-dev-console/pkg/runtime"
)

// KagentAPIVersion is the API version of the kagent objects (docs/06 §9.1;
// kagent v1.1.0-beta1, CRD v1alpha3, G1 SP-34).
const KagentAPIVersion = "api.kagent.dev/v1alpha3"

// ModelConfigName is the ModelConfig of a Model, adc-model-<m> (docs/06
// §1.2).
func ModelConfigName(model string) string { return "adc-model-" + model }

// providers maps the console provider to the ModelConfig provider and its
// block. The MVP maps anthropic only (docs/00 §21.7, §21.8).
var providers = map[v1alpha1.ModelProvider]struct{ provider, block string }{
	v1alpha1.ModelProviderAnthropic: {"Anthropic", "anthropic"},
}

// Model returns the ModelConfig adc-model-<m> of a valid Model
// (runtime.RuntimeAdapter.GenerateModel; docs/06 §3.2) with cred as its
// inference credential (apiKeySecret / apiKeySecretKey). Only the fields that
// have a value are written, each as stored (decimals are strings, json an
// object): a common field at spec.<name>, any other at
// spec.<block>.<name>, "." in a name meaning nesting. Errors:
// *errs.UnsupportedError for a provider other than anthropic.
func (g *Generator) Model(m *v1alpha1.Model, cred runtime.SecretKeyRef) ([]core.Manifest, error) {
	p, ok := providers[m.Spec.Provider]
	if !ok {
		return nil, &errs.UnsupportedError{Feature: fmt.Sprintf("model provider %q", m.Spec.Provider)}
	}
	block := map[string]any{}
	if m.Spec.BaseURL != "" {
		block["baseUrl"] = m.Spec.BaseURL
	}
	spec := map[string]any{
		"provider": p.provider,
		"model":    m.Spec.ModelID,
	}
	if cred.Name != "" {
		spec["apiKeySecret"] = cred.Name
		spec["apiKeySecretKey"] = cred.Key
	}
	names := make([]string, 0, len(m.Spec.Fields))
	for n := range m.Spec.Fields {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		v, err := fieldValue(m.Spec.Fields[n].Raw)
		if err != nil {
			return nil, fmt.Errorf("agent: Model %q field %q: %w", m.Name, n, err)
		}
		if v == nil {
			continue // no value: not sent (docs/00 §19.4)
		}
		target := block
		if slices.Contains(g.cfg.CommonFields, n) {
			target = spec
		}
		if err := setPath(target, strings.Split(n, "."), v); err != nil {
			return nil, fmt.Errorf("agent: Model %q field %q: %w", m.Name, n, err)
		}
	}
	if len(block) > 0 {
		spec[p.block] = block
	}
	u := manifest.New(KagentAPIVersion, "ModelConfig", g.cfg.RuntimeNamespace, ModelConfigName(m.Name),
		manifest.Owner{Kind: core.KindModel, Name: m.Name})
	u.Object["spec"] = spec
	return manifest.Manifests(u)
}

// fieldValue decodes a stored field value; nil for null or "" (no value).
// Numbers keep their literal form.
func fieldValue(raw []byte) (any, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, nil
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var v any
	if err := d.Decode(&v); err != nil {
		return nil, err
	}
	if s, ok := v.(string); ok && s == "" {
		return nil, nil
	}
	return v, nil
}

// setPath sets obj[path[0]]...[path[n-1]] = v, creating nested objects.
func setPath(obj map[string]any, path []string, v any) error {
	for _, k := range path[:len(path)-1] {
		next, ok := obj[k]
		if !ok {
			n := map[string]any{}
			obj[k] = n
			obj = n
			continue
		}
		n, ok := next.(map[string]any)
		if !ok {
			return fmt.Errorf("%q is both a value and an object", k)
		}
		obj = n
	}
	last := path[len(path)-1]
	if _, ok := obj[last]; ok {
		return fmt.Errorf("%q is set twice", last)
	}
	obj[last] = v
	return nil
}
