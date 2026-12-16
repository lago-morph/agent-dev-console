package validate

import (
	"sort"
	"strings"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
)

// maxPromptBytes is the Prompt text limit (DM-INV-20, docs/00 §18.8).
const maxPromptBytes = 64 << 10

// reservedEndpointNames collide with paths of the Inbound Auth Proxy
// (DM-INV-39).
var reservedEndpointNames = []string{"healthz", "livez", "readyz", "metrics"}

// reservedModelNames are shadowed by the E45 path /api/v1/models/providers
// (provisional R0 decision 11, bead adc-mee).
var reservedModelNames = []string{"providers"}

// authHeaders may never be copied into a webhook message (DM-INV-42).
var authHeaders = []string{"authorization", "cookie", "proxy-authorization", "webhook-signature", "x-hub-signature-256", "x-hub-signature"}

func prompt(f *findings, s *v1alpha1.PromptSpec) {
	switch {
	case s.Text == "":
		f.add("spec.text", errs.CodeInvalidSpec, "required")
	case len(s.Text) > maxPromptBytes:
		f.add("spec.text", errs.CodePromptTooLarge, "%d bytes; at most %d (DM-INV-20)", len(s.Text), maxPromptBytes)
	}
}

func credential(f *findings, s *v1alpha1.CredentialSpec) {
	enum(f, "spec.type", s.Type, v1alpha1.CredentialTypeAPIKey, v1alpha1.CredentialTypeBearerToken,
		v1alpha1.CredentialTypeWebhookSharedSecret, v1alpha1.CredentialTypeGeneric)
	r := s.Source.RemoteRef
	enum(f, "spec.source.remoteRef.storeRef.kind", r.StoreRef.Kind, "SecretStore", "ClusterSecretStore")
	if r.StoreRef.Name == "" {
		f.add("spec.source.remoteRef.storeRef.name", errs.CodeInvalidSpec, "required")
	}
	if r.Key == "" {
		f.add("spec.source.remoteRef.key", errs.CodeInvalidSpec, "required")
	}
	if s.ValueVersion < 1 {
		f.add("spec.valueVersion", errs.CodeInvalidSpec, "must be at least 1")
	}
}

func model(f *findings, name string, s *v1alpha1.ModelSpec) {
	for _, r := range reservedModelNames {
		if name == r {
			f.add("metadata.name", errs.CodeReservedName, "%q is reserved", name)
		}
	}
	enum(f, "spec.provider", s.Provider, v1alpha1.ModelProviderAnthropic, v1alpha1.ModelProviderBedrock, v1alpha1.ModelProviderOpenAI)
	if s.ModelID == "" {
		f.add("spec.modelId", errs.CodeInvalidSpec, "required")
	}
	switch {
	case s.BaseURL == "":
		f.add("spec.baseUrl", errs.CodeBaseURLRequired, "required (A-30)")
	case !httpsRE.MatchString(s.BaseURL):
		f.add("spec.baseUrl", errs.CodeInvalidSpec, "must be an https:// URL (docs/00 §20.4)")
	}
	slot(f, "spec.", errs.CodeCredentialSlotInvalid, s.CredentialRef, s.SecretRef)
	keys := make([]string, 0, len(s.Fields))
	for k := range s.Fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if t := strings.TrimSpace(string(s.Fields[k].Raw)); t == "" || t == "null" || t == `""` {
			f.add("spec.fields."+k, errs.CodeInvalidSpec, "empty values are not stored (docs/00 §19.4)")
		}
	}
}

func endpoint(f *findings, name string, s *v1alpha1.EndpointSpec) {
	for _, r := range reservedEndpointNames {
		if name == r {
			f.add("metadata.name", errs.CodeReservedName, "%q is reserved by the Inbound Auth Proxy (DM-INV-39)", name)
		}
	}
	enum(f, "spec.type", s.Type, v1alpha1.EndpointTypeOpen, v1alpha1.EndpointTypeWebhook, v1alpha1.EndpointTypeBearerToken)
	switch s.Type {
	case v1alpha1.EndpointTypeOpen:
		if s.CredentialRef != nil {
			f.add("spec.credentialRef", errs.CodeCredentialForbidden, "an open Endpoint has no credential (DM-INV-33)")
		}
		if s.SecretRef != nil {
			f.add("spec.secretRef", errs.CodeCredentialForbidden, "an open Endpoint has no credential (DM-INV-33)")
		}
		localRef(f, "spec.credentialRef", s.CredentialRef)
		secretRef(f, "spec.secretRef", s.SecretRef)
	case v1alpha1.EndpointTypeWebhook, v1alpha1.EndpointTypeBearerToken:
		slot(f, "spec.", errs.CodeCredentialRequired, s.CredentialRef, s.SecretRef)
	}
	w := s.Webhook
	if w == nil {
		return
	}
	if s.Type != v1alpha1.EndpointTypeWebhook {
		f.add("spec.webhook", errs.CodeInvalidSpec, "webhook settings apply only to type webhook")
	}
	if w.ExternalConfigURL != "" && !httpsRE.MatchString(w.ExternalConfigURL) {
		f.add("spec.webhook.externalConfigUrl", errs.CodeInvalidSpec, "must be an https:// URL (docs/00 §20.4)")
	}
	for i, h := range w.Payload.IncludeHeaders {
		for _, a := range authHeaders {
			if strings.EqualFold(h, a) {
				f.add(pathIndex("spec.webhook.payload.includeHeaders", i), errs.CodeAuthHeaderNotForwardable,
					"%s cannot be copied into the message (DM-INV-42)", h)
			}
		}
	}
}
