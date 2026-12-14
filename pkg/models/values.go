package models

import (
	"fmt"
	"slices"
)

// Values is the Helm values block models (docs/04 §9.1, docs/05 §3.2.1) as
// the chart renders it into the console configuration.
type Values struct {
	// CommonFields are offered for every provider (docs/00 §19.6 Q-53).
	CommonFields []FieldValues `json:"commonFields,omitempty"`
	// Providers is keyed by provider name.
	Providers map[string]ProviderValues `json:"providers"`
}

// ProviderValues is models.providers.<provider>.
type ProviderValues struct {
	Models []string      `json:"models"`
	Fields []FieldValues `json:"fields,omitempty"`
}

// FieldValues is one entry of models.providers.<provider>.fields[] or
// models.commonFields[].
type FieldValues struct {
	Name   string    `json:"name"`
	Type   FieldType `json:"type"`
	Values []string  `json:"values,omitempty"`
	// Default is a UI hint only (never stored or sent), except for a
	// required field, which the form pre-fills with it.
	Default any `json:"default,omitempty"`
	// Required: the API provider requires the field; the values must give
	// it a default (docs/00 §19.6 Q-52).
	Required bool `json:"required,omitempty"`
}

// providerOrder is the fixed order of Providers (docs/00 §19.4).
var providerOrder = []string{"anthropic", "bedrock", "openai"}

// mvpProviders are the providers the MVP accepts (docs/00 §21.7, §21.8).
var mvpProviders = []string{"anthropic"}

// field is a resolved field definition.
type field struct {
	def      FieldDef
	required bool
}

type provider struct {
	name   string
	models []string
	fields []field // provider fields, then common fields
}

type catalog struct {
	providers []provider // in providerOrder
}

// NewModelCatalog validates the Helm values and builds the catalogue. An
// invalid value is a start-up error naming the Helm key (IT-MCAT-04): a
// provider other than the MVP's, a field without name or with an unknown
// type, an enum field without values, values on a non-enum field, a default
// that does not match the type, a required field without default, or a
// field name defined twice for one provider (incl. the common fields).
func NewModelCatalog(v Values) (ModelCatalog, error) {
	common, err := resolveFields("models.commonFields", v.CommonFields)
	if err != nil {
		return nil, err
	}
	c := &catalog{}
	for name := range v.Providers {
		if !slices.Contains(mvpProviders, name) {
			return nil, fmt.Errorf("models.providers.%s: provider not supported (supported: %v)", name, mvpProviders)
		}
	}
	for _, name := range providerOrder {
		pv, ok := v.Providers[name]
		if !ok {
			continue
		}
		key := "models.providers." + name
		for i, m := range pv.Models {
			if m == "" {
				return nil, fmt.Errorf("%s.models[%d]: empty model id", key, i)
			}
		}
		own, err := resolveFields(key+".fields", pv.Fields)
		if err != nil {
			return nil, err
		}
		fields := append(own, common...)
		seen := map[string]bool{}
		for _, f := range fields {
			if seen[f.def.Name] {
				return nil, fmt.Errorf("%s.fields: field %q is defined twice (incl. models.commonFields)", key, f.def.Name)
			}
			seen[f.def.Name] = true
		}
		c.providers = append(c.providers, provider{name: name, models: slices.Clone(pv.Models), fields: fields})
	}
	return c, nil
}

func resolveFields(key string, in []FieldValues) ([]field, error) {
	out := make([]field, 0, len(in))
	for i, fv := range in {
		k := fmt.Sprintf("%s[%d]", key, i)
		if fv.Name == "" {
			return nil, fmt.Errorf("%s.name: missing", k)
		}
		switch fv.Type {
		case FieldTypeString, FieldTypeInteger, FieldTypeDecimal, FieldTypeBoolean, FieldTypeJSON:
			if len(fv.Values) > 0 {
				return nil, fmt.Errorf("%s.values: only an enum field has values", k)
			}
		case FieldTypeEnum:
			if len(fv.Values) == 0 {
				return nil, fmt.Errorf("%s.values: an enum field needs values", k)
			}
		case "":
			return nil, fmt.Errorf("%s.type: missing", k)
		default:
			return nil, fmt.Errorf("%s.type: unknown type %q", k, fv.Type)
		}
		def := FieldDef{Name: fv.Name, Type: fv.Type, Values: slices.Clone(fv.Values), Default: fv.Default}
		if fv.Default != nil {
			if msg := checkValue(def, fv.Default); msg != "" {
				return nil, fmt.Errorf("%s.default: %s", k, msg)
			}
		}
		if fv.Required && fv.Default == nil {
			return nil, fmt.Errorf("%s.default: a required field needs a default", k)
		}
		out = append(out, field{def: def, required: fv.Required})
	}
	return out, nil
}
