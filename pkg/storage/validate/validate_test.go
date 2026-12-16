package validate_test

import (
	"strings"
	"testing"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
	"github.com/lago-morph/agent-dev-console/pkg/storage"
	"github.com/lago-morph/agent-dev-console/pkg/storage/validate"
)

const credID = "0b0c1d2e-0000-4000-8000-000000000007"

type tcase struct {
	name       string
	objName    string
	spec       any
	path, code string // empty: valid
}

func run(t *testing.T, kind core.Kind, cases []tcase) {
	t.Helper()
	for _, tc := range cases {
		n := tc.objName
		if n == "" {
			n = "sample"
		}
		fe := validate.Object(&storage.Record{Kind: kind, ID: credID, Name: n, Spec: tc.spec})
		if tc.path == "" {
			if fe != nil {
				t.Errorf("%s %s: unexpected %+v", kind, tc.name, fe)
			}
			continue
		}
		found := false
		for _, f := range fe {
			if f.Path == tc.path && f.Code == tc.code {
				found = true
			}
		}
		if !found {
			t.Errorf("%s %s: got %+v, want %s at %s", kind, tc.name, fe, tc.code, tc.path)
		}
	}
}

func ref() *v1alpha1.LocalObjectRef { return &v1alpha1.LocalObjectRef{ID: credID} }
func sref() *v1alpha1.SecretKeyRef  { return &v1alpha1.SecretKeyRef{Name: "s", Key: "k"} }

func TestValidatePrompt(t *testing.T) {
	run(t, core.KindPrompt, []tcase{
		{name: "valid", spec: &v1alpha1.PromptSpec{Text: "hi"}},
		{name: "64 KiB", spec: &v1alpha1.PromptSpec{Text: strings.Repeat("x", 64<<10)}},
		{name: "too large", spec: &v1alpha1.PromptSpec{Text: strings.Repeat("x", 64<<10+1)}, path: "spec.text", code: errs.CodePromptTooLarge},
		{name: "empty", spec: &v1alpha1.PromptSpec{}, path: "spec.text", code: errs.CodeInvalidSpec},
		{name: "name 63 chars", objName: strings.Repeat("a", 63), spec: &v1alpha1.PromptSpec{Text: "hi"}},
		{name: "name 64 chars", objName: strings.Repeat("a", 64), spec: &v1alpha1.PromptSpec{Text: "hi"}, path: "metadata.name", code: errs.CodeInvalidSpec},
		{name: "name with dot", objName: "a.b", spec: &v1alpha1.PromptSpec{Text: "hi"}, path: "metadata.name", code: errs.CodeInvalidSpec},
		{name: "name ends with dash", objName: "a-", spec: &v1alpha1.PromptSpec{Text: "hi"}, path: "metadata.name", code: errs.CodeInvalidSpec},
		{name: "wrong spec type", spec: &v1alpha1.ModelSpec{}, path: "spec", code: errs.CodeInvalidSpec},
	})
}

func cred(typ v1alpha1.CredentialType, kind string, version int64) *v1alpha1.CredentialSpec {
	return &v1alpha1.CredentialSpec{Type: typ, ValueVersion: version, Source: v1alpha1.CredentialSource{RemoteRef: v1alpha1.CredentialRemoteRef{
		StoreRef: v1alpha1.SecretStoreRef{Kind: kind, Name: "vault"}, Key: "adc/credentials/x",
	}}}
}

func TestValidateCredential(t *testing.T) {
	noKey := cred("generic", "SecretStore", 1)
	noKey.Source.RemoteRef.Key = ""
	run(t, core.KindCredential, []tcase{
		{name: "valid", spec: cred("webhook-shared-secret", "ClusterSecretStore", 1)},
		{name: "basic-auth withdrawn", spec: cred("basic-auth", "SecretStore", 1), path: "spec.type", code: errs.CodeInvalidSpec},
		{name: "no type", spec: cred("", "SecretStore", 1), path: "spec.type", code: errs.CodeInvalidSpec},
		{name: "store kind", spec: cred("generic", "Vault", 1), path: "spec.source.remoteRef.storeRef.kind", code: errs.CodeInvalidSpec},
		{name: "no key", spec: noKey, path: "spec.source.remoteRef.key", code: errs.CodeInvalidSpec},
		{name: "valueVersion 0", spec: cred("generic", "SecretStore", 0), path: "spec.valueVersion", code: errs.CodeInvalidSpec},
	})
}

func mdl(mut func(*v1alpha1.ModelSpec)) *v1alpha1.ModelSpec {
	m := &v1alpha1.ModelSpec{Provider: "anthropic", ModelID: "claude-haiku-5-5", BaseURL: "https://api.anthropic.com", CredentialRef: ref()}
	if mut != nil {
		mut(m)
	}
	return m
}

func TestValidateModel(t *testing.T) {
	run(t, core.KindModel, []tcase{
		{name: "valid credentialRef", spec: mdl(nil)},
		{name: "valid secretRef", spec: mdl(func(m *v1alpha1.ModelSpec) { m.CredentialRef, m.SecretRef = nil, sref() })},
		{name: "valid fields", spec: mdl(func(m *v1alpha1.ModelSpec) {
			m.Fields = map[string]apiextensionsv1.JSON{"maxTokens": {Raw: []byte("10")}}
		})},
		{name: "reserved name providers", objName: "providers", spec: mdl(nil), path: "metadata.name", code: errs.CodeReservedName},
		{name: "provider", spec: mdl(func(m *v1alpha1.ModelSpec) { m.Provider = "azure" }), path: "spec.provider", code: errs.CodeInvalidSpec},
		{name: "modelId", spec: mdl(func(m *v1alpha1.ModelSpec) { m.ModelID = "" }), path: "spec.modelId", code: errs.CodeInvalidSpec},
		{name: "no baseUrl", spec: mdl(func(m *v1alpha1.ModelSpec) { m.BaseURL = "" }), path: "spec.baseUrl", code: errs.CodeBaseURLRequired},
		{name: "http baseUrl", spec: mdl(func(m *v1alpha1.ModelSpec) { m.BaseURL = "http://a" }), path: "spec.baseUrl", code: errs.CodeInvalidSpec},
		{name: "no credential", spec: mdl(func(m *v1alpha1.ModelSpec) { m.CredentialRef = nil }), path: "spec.credentialRef", code: errs.CodeCredentialSlotInvalid},
		{name: "both", spec: mdl(func(m *v1alpha1.ModelSpec) { m.SecretRef = sref() }), path: "spec.secretRef", code: errs.CodeCredentialSlotInvalid},
		{name: "bad id", spec: mdl(func(m *v1alpha1.ModelSpec) { m.CredentialRef.ID = "x" }), path: "spec.credentialRef.id", code: errs.CodeInvalidSpec},
		{name: "bad secret key", spec: mdl(func(m *v1alpha1.ModelSpec) {
			m.CredentialRef, m.SecretRef = nil, &v1alpha1.SecretKeyRef{Name: "s", Key: "a/b"}
		}), path: "spec.secretRef.key", code: errs.CodeInvalidSpec},
		{name: "empty field value", spec: mdl(func(m *v1alpha1.ModelSpec) {
			m.Fields = map[string]apiextensionsv1.JSON{"cacheTTL": {Raw: []byte(`""`)}}
		}), path: "spec.fields.cacheTTL", code: errs.CodeInvalidSpec},
	})
}

func ep(typ v1alpha1.EndpointType, mut func(*v1alpha1.EndpointSpec)) *v1alpha1.EndpointSpec {
	e := &v1alpha1.EndpointSpec{Type: typ, Internal: true}
	if typ != v1alpha1.EndpointTypeOpen {
		e.CredentialRef = ref()
	}
	if mut != nil {
		mut(e)
	}
	return e
}

func TestValidateEndpoint(t *testing.T) {
	hdrs := func(h ...string) func(*v1alpha1.EndpointSpec) {
		return func(e *v1alpha1.EndpointSpec) {
			e.Webhook = &v1alpha1.WebhookEndpointSpec{Payload: v1alpha1.WebhookPayload{IncludeHeaders: h}}
		}
	}
	run(t, core.KindEndpoint, []tcase{
		{name: "open", spec: ep("open", nil)},
		{name: "webhook", spec: ep("webhook", hdrs("X-GitHub-Event"))},
		{name: "bearer secretRef", spec: ep("bearer-token", func(e *v1alpha1.EndpointSpec) { e.CredentialRef, e.SecretRef = nil, sref() })},
		{name: "type", spec: ep("mtls", nil), path: "spec.type", code: errs.CodeInvalidSpec},
		{name: "open with credentialRef", spec: ep("open", func(e *v1alpha1.EndpointSpec) { e.CredentialRef = ref() }), path: "spec.credentialRef", code: errs.CodeCredentialForbidden},
		{name: "open with secretRef", spec: ep("open", func(e *v1alpha1.EndpointSpec) { e.SecretRef = sref() }), path: "spec.secretRef", code: errs.CodeCredentialForbidden},
		{name: "webhook without credential", spec: ep("webhook", func(e *v1alpha1.EndpointSpec) { e.CredentialRef = nil }), path: "spec.credentialRef", code: errs.CodeCredentialRequired},
		{name: "bearer with both", spec: ep("bearer-token", func(e *v1alpha1.EndpointSpec) { e.SecretRef = sref() }), path: "spec.secretRef", code: errs.CodeCredentialSlotInvalid},
		{name: "webhook settings on bearer", spec: ep("bearer-token", hdrs("X-A")), path: "spec.webhook", code: errs.CodeInvalidSpec},
		{name: "reserved healthz", objName: "healthz", spec: ep("open", nil), path: "metadata.name", code: errs.CodeReservedName},
		{name: "reserved metrics", objName: "metrics", spec: ep("open", nil), path: "metadata.name", code: errs.CodeReservedName},
		{name: "Authorization header", spec: ep("webhook", hdrs("Authorization")), path: "spec.webhook.payload.includeHeaders[0]", code: errs.CodeAuthHeaderNotForwardable},
		{name: "cookie header", spec: ep("webhook", hdrs("X-A", "COOKIE")), path: "spec.webhook.payload.includeHeaders[1]", code: errs.CodeAuthHeaderNotForwardable},
		{name: "signature header", spec: ep("webhook", hdrs("X-Hub-Signature-256")), path: "spec.webhook.payload.includeHeaders[0]", code: errs.CodeAuthHeaderNotForwardable},
		{name: "Bitbucket signature header", spec: ep("webhook", hdrs("x-hub-signature")), path: "spec.webhook.payload.includeHeaders[0]", code: errs.CodeAuthHeaderNotForwardable},
		{name: "webhook-signature", spec: ep("webhook", hdrs("webhook-signature")), path: "spec.webhook.payload.includeHeaders[0]", code: errs.CodeAuthHeaderNotForwardable},
		{name: "proxy-authorization", spec: ep("webhook", hdrs("Proxy-Authorization")), path: "spec.webhook.payload.includeHeaders[0]", code: errs.CodeAuthHeaderNotForwardable},
		{name: "externalConfigUrl http", spec: ep("webhook", func(e *v1alpha1.EndpointSpec) {
			e.Webhook = &v1alpha1.WebhookEndpointSpec{ExternalConfigURL: "http://x"}
		}), path: "spec.webhook.externalConfigUrl", code: errs.CodeInvalidSpec},
	})
}

func TestChange(t *testing.T) {
	before := &storage.Record{Kind: core.KindCredential, Spec: cred("generic", "SecretStore", 1)}
	same := &storage.Record{Kind: core.KindCredential, Spec: cred("generic", "SecretStore", 2)}
	if fe := validate.Change(before, same); fe != nil {
		t.Errorf("value version bump: %+v", fe)
	}
	retyped := &storage.Record{Kind: core.KindCredential, Spec: cred("api-key", "ClusterSecretStore", 1)}
	fe := validate.Change(before, retyped)
	if len(fe) != 2 || fe[0].Path != "spec.type" || fe[1].Path != "spec.source" {
		t.Errorf("Change = %+v", fe)
	}
}
