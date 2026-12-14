// Package models holds the ModelCatalog (docs/04 §4.2.17): the read-only
// view of the Helm values models.providers (docs/05 §3.2.1), rendered into
// the console configuration.
package models

import "github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"

// FieldType is the type of a model-specific field.
type FieldType string

// The field types (docs/05 §3.2.1).
const (
	FieldTypeString  FieldType = "string"
	FieldTypeInteger FieldType = "integer"
	FieldTypeDecimal FieldType = "decimal"
	FieldTypeBoolean FieldType = "boolean"
	FieldTypeEnum    FieldType = "enum"
	FieldTypeJSON    FieldType = "json"
)

// FieldDef is one field definition of a provider
// (models.providers.<provider>.fields[]).
type FieldDef struct {
	// Name is the field below the provider block; "." = nesting.
	Name string    `json:"name"`
	Type FieldType `json:"type"`
	// Values are the allowed values (enum only).
	Values []string `json:"values,omitempty"`
	// Default is the kagent default: a UI hint only, never stored or sent.
	Default any `json:"default,omitempty"`
	// Required: the field must be set on every Model of the provider
	// (docs/05 §3.2.1, docs/00 §19.6 Q-52).
	Required bool `json:"required,omitempty"`
}

// Provider is one configured provider.
type Provider struct {
	Name   string     `json:"name"`   // anthropic | bedrock | openai
	Models []string   `json:"models"` // models.providers.<provider>.models
	Fields []FieldDef `json:"fields"` // models.providers.<provider>.fields
}

// ModelCatalog is the configured set of providers, model ids and
// model-specific fields (FR-050, FR-054, FR-056, FR-057; DM-INV-41). All
// methods are pure.
type ModelCatalog interface {
	// Providers returns the configured providers in fixed order.
	Providers() []Provider
	// Check validates a Model (DM-INV-41): modelId listed for the provider,
	// every fields key defined, value of the field's type, enum value in
	// Values. It returns nil or a *errs.ValidationError with code
	// ModelNotAvailable or FieldNotAvailable. Empty values must have been
	// dropped by the caller (they are not stored, docs/00 §19.4).
	Check(provider, modelID string, fields map[string]any) error
	// Removed lists what a new catalogue removes that is still used by the
	// given Models (model ids, fields, allowed enum values). It is used by
	// the Helm pre-upgrade hook (A-42): an empty result ⇔ the upgrade may
	// proceed. The hook also checks Endpoints against the new
	// inbound.<side>.baseUrl (docs/00 §19.6 Q-51).
	Removed(next ModelCatalog, models []v1alpha1.Model) []Violation
}

// Violation names one blocking object and what it uses, e.g. {"Model",
// "alpha", "field openai.seed"} or {"Endpoint", "api",
// "inbound.external.baseUrl"}.
type Violation struct{ Kind, Object, What string }
