package models

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
)

// Providers implements ModelCatalog. It returns copies; the fields of each
// provider are its own fields followed by models.commonFields (Q-53), as the
// E45 response lists them.
func (c *catalog) Providers() []Provider {
	out := make([]Provider, len(c.providers))
	for i, p := range c.providers {
		fields := make([]FieldDef, len(p.fields))
		for j, f := range p.fields {
			fields[j] = f.def
			fields[j].Values = slices.Clone(f.def.Values)
		}
		out[i] = Provider{Name: p.name, Models: slices.Clone(p.models), Fields: fields}
	}
	return out
}

func (c *catalog) provider(name string) (provider, bool) {
	for _, p := range c.providers {
		if p.name == name {
			return p, true
		}
	}
	return provider{}, false
}

// Check implements ModelCatalog (DM-INV-41).
func (c *catalog) Check(providerName, modelID string, fields map[string]any) error {
	p, ok := c.provider(providerName)
	if !ok {
		return &errs.ValidationError{Fields: []errs.FieldError{{
			Path: "spec.provider", Code: errs.CodeModelNotAvailable,
			Message: fmt.Sprintf("provider %q is not configured", providerName),
		}}}
	}
	var fe []errs.FieldError
	if !slices.Contains(p.models, modelID) {
		fe = append(fe, errs.FieldError{
			Path: "spec.modelId", Code: errs.CodeModelNotAvailable,
			Message: fmt.Sprintf("model %q is not offered for provider %s", modelID, p.name),
		})
	}
	names := make([]string, 0, len(fields))
	for n := range fields {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		f, ok := findField(p.fields, n)
		if !ok {
			fe = append(fe, errs.FieldError{
				Path: "spec.fields." + n, Code: errs.CodeFieldNotAvailable,
				Message: fmt.Sprintf("field %q is not defined for provider %s", n, p.name),
			})
			continue
		}
		if msg := checkValue(f.def, fields[n]); msg != "" {
			fe = append(fe, errs.FieldError{Path: "spec.fields." + n, Code: errs.CodeFieldNotAvailable, Message: msg})
		}
	}
	for _, f := range p.fields {
		if _, set := fields[f.def.Name]; f.def.Required && !set {
			fe = append(fe, errs.FieldError{
				Path: "spec.fields." + f.def.Name, Code: errs.CodeFieldNotAvailable,
				Message: "required field is not set",
			})
		}
	}
	if len(fe) > 0 {
		return &errs.ValidationError{Fields: fe}
	}
	return nil
}

func findField(fields []field, name string) (field, bool) {
	for _, f := range fields {
		if f.def.Name == name {
			return f, true
		}
	}
	return field{}, false
}

var decimalRE = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?$`)

// checkValue returns "" if v is a valid value of the field, else the reason.
// Values arrive as decoded JSON (numbers as float64 or json.Number); a
// decimal is a string (docs/05 §3.2: stored as string, e.g. "0.2").
func checkValue(def FieldDef, v any) string {
	switch def.Type {
	case FieldTypeString:
		if _, ok := v.(string); ok {
			return ""
		}
		return "value must be a string"
	case FieldTypeInteger:
		if isInteger(v) {
			return ""
		}
		return "value must be an integer"
	case FieldTypeDecimal:
		if s, ok := v.(string); ok && decimalRE.MatchString(s) {
			return ""
		}
		return `value must be a decimal number written as a string, e.g. "0.2"`
	case FieldTypeBoolean:
		if _, ok := v.(bool); ok {
			return ""
		}
		return "value must be a boolean"
	case FieldTypeEnum:
		if s, ok := v.(string); ok && slices.Contains(def.Values, s) {
			return ""
		}
		return fmt.Sprintf("value must be one of %v", def.Values)
	case FieldTypeJSON:
		if _, ok := v.(map[string]any); ok {
			return ""
		}
		return "value must be a JSON object"
	}
	return fmt.Sprintf("unknown field type %q", def.Type)
}

func isInteger(v any) bool {
	switch n := v.(type) {
	case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64:
		return true
	case float64:
		return n == math.Trunc(n) && !math.IsInf(n, 0)
	case float32:
		return float64(n) == math.Trunc(float64(n))
	case json.Number:
		_, err := n.Int64()
		return err == nil
	}
	return false
}

// Removed implements ModelCatalog: what next no longer offers that a Model
// uses (provider, model id, field, allowed enum value; docs/05 §3.2.1, A-42,
// I-38). Violations are in the order of models, then field name.
func (c *catalog) Removed(next ModelCatalog, models []v1alpha1.Model) []Violation {
	nextProviders := map[string]Provider{}
	for _, p := range next.Providers() {
		nextProviders[p.Name] = p
	}
	var out []Violation
	for _, m := range models {
		add := func(what string) {
			out = append(out, Violation{Kind: "Model", Object: m.Name, What: what})
		}
		prov := string(m.Spec.Provider)
		np, ok := nextProviders[prov]
		if !ok {
			add("provider " + prov)
			continue
		}
		if !slices.Contains(np.Models, m.Spec.ModelID) {
			add("model id " + prov + "/" + m.Spec.ModelID)
		}
		names := make([]string, 0, len(m.Spec.Fields))
		for n := range m.Spec.Fields {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			i := slices.IndexFunc(np.Fields, func(f FieldDef) bool { return f.Name == n })
			if i < 0 {
				add("field " + prov + "." + n)
				continue
			}
			if def := np.Fields[i]; def.Type == FieldTypeEnum {
				var s string
				if json.Unmarshal(m.Spec.Fields[n].Raw, &s) == nil && !slices.Contains(def.Values, s) {
					add(fmt.Sprintf("value %q of field %s.%s", s, prov, n))
				}
			}
		}
	}
	return out
}
