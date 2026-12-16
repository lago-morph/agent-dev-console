package configmap_test

import (
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/storage"
	"github.com/lago-morph/agent-dev-console/pkg/storage/configmap"
)

// Stable ids of the fixture objects.
const (
	idWorker     = "0b0c1d2e-0000-4000-8000-000000000001"
	idModel      = "0b0c1d2e-0000-4000-8000-000000000002"
	idModel2     = "0b0c1d2e-0000-4000-8000-000000000003"
	idConnection = "0b0c1d2e-0000-4000-8000-000000000004"
	idGitRepo    = "0b0c1d2e-0000-4000-8000-000000000005"
	idPrompt     = "0b0c1d2e-0000-4000-8000-000000000006"
	idCredential = "0b0c1d2e-0000-4000-8000-000000000007"
	idEndpoint   = "0b0c1d2e-0000-4000-8000-000000000008"
	idEndpoint2  = "0b0c1d2e-0000-4000-8000-000000000009"
	idCred2      = "0b0c1d2e-0000-4000-8000-00000000000a"
)

const namespace = "adc-system"

// shippedFlags are the shipped chart defaults (docs/05 §2.2.1).
func shippedFlags() map[core.Kind]core.Flags {
	return map[core.Kind]core.Flags{
		core.KindWorker:        {},
		core.KindPrompt:        {},
		core.KindModel:         {AdminEdit: true},
		core.KindConnection:    {AdminEdit: true},
		core.KindGitRepository: {AdminEdit: true},
		core.KindCredential:    {AdminEdit: true},
		core.KindEndpoint:      {AdminEdit: true},
	}
}

func newBackend() *configmap.Backend {
	b, err := configmap.New(configmap.Options{GitOpsPath: "console/", Namespace: namespace, Flags: shippedFlags()})
	if err != nil {
		panic(err)
	}
	return b
}

func ptr[T any](v T) *T { return &v }

func perms(edit, connect bool) v1alpha1.Permissions {
	return v1alpha1.Permissions{AdminEdit: ptr(edit), AdminConnect: ptr(connect)}
}

func ref(id string) *v1alpha1.LocalObjectRef { return &v1alpha1.LocalObjectRef{ID: id} }

func wref(id string, locked bool) v1alpha1.WorkerRef {
	r := v1alpha1.WorkerRef{LocalObjectRef: v1alpha1.LocalObjectRef{ID: id}}
	if locked {
		r.AdminRelate = ptr(true)
	}
	return r
}

func rec(kind core.Kind, id, name string, spec any) *storage.Record {
	return &storage.Record{Kind: kind, ID: id, Name: name, SchemaVersion: storage.SchemaV1Alpha1, Spec: spec}
}

// fixtures are the IT-CODEC-01 objects, one golden each. modelFields lets a
// test build the Model fields map in a different insertion order.
func fixtures(modelFields func() map[string]apiextensionsv1.JSON) map[string]*storage.Record {
	text := "Review the change.\nBe brief."
	return map[string]*storage.Record{
		"worker": rec(core.KindWorker, idWorker, "review", &v1alpha1.WorkerSpec{
			CommonSpec: v1alpha1.CommonSpec{Description: "Reviews pull requests", Permissions: perms(false, false)},
			SystemPrompt: []v1alpha1.PromptChainItem{
				{PromptRef: ref(idPrompt), RelationLock: v1alpha1.RelationLock{AdminRelate: ptr(true)}},
				{Text: &text},
			},
			ModelRefs:         []v1alpha1.WorkerRef{wref(idModel, false), wref(idModel2, true)},
			ConnectionRefs:    []v1alpha1.WorkerRef{wref(idConnection, false)},
			GitRepositoryRefs: []v1alpha1.WorkerRef{wref(idGitRepo, false)},
			EndpointRefs:      []v1alpha1.WorkerRef{wref(idEndpoint, false)},
		}),
		"model-credentialref": rec(core.KindModel, idModel, "alpha", &v1alpha1.ModelSpec{
			CommonSpec:    v1alpha1.CommonSpec{Description: "Fast tier", Permissions: perms(true, false)},
			Provider:      v1alpha1.ModelProviderAnthropic,
			ModelID:       "claude-haiku-5-5",
			BaseURL:       "https://api.anthropic.com",
			CredentialRef: ref(idCredential),
			Fields:        modelFields(),
		}),
		"model-secretref": rec(core.KindModel, idModel2, "beta", &v1alpha1.ModelSpec{
			CommonSpec:            v1alpha1.CommonSpec{Permissions: perms(true, false)},
			Provider:              v1alpha1.ModelProviderAnthropic,
			ModelID:               "claude-sonnet-5-5",
			BaseURL:               "https://api.anthropic.com",
			SecretRef:             &v1alpha1.SecretKeyRef{Name: "anthropic", Key: "api_key"},
			CredentialAdminRelate: ptr(true),
		}),
		"connection": rec(core.KindConnection, idConnection, "github-api", &v1alpha1.ConnectionSpec{
			CommonSpec: v1alpha1.CommonSpec{Permissions: perms(true, false)},
			Egress: v1alpha1.EgressSpec{Origins: []v1alpha1.EgressOrigin{
				{Name: "api", Origin: "https://api.github.com", Rules: []v1alpha1.EgressRule{
					{ID: "r1", Path: "/repos", Methods: []v1alpha1.HTTPMethod{"GET", "POST"}},
				}, Credential: &v1alpha1.CredentialBinding{
					CredentialRef: ref(idCred2), In: "header", Name: "Authorization", Format: "Bearer {{value}}",
				}},
				{Name: "uploads", Origin: "https://uploads.github.com", Credential: &v1alpha1.CredentialBinding{
					CredentialRef: ref(idCred2), In: "header", Name: "Authorization", Format: "Bearer {{value}}",
				}},
			}},
		}),
		"connection-secretref": rec(core.KindConnection, "0b0c1d2e-0000-4000-8000-00000000000b", "search", &v1alpha1.ConnectionSpec{
			CommonSpec: v1alpha1.CommonSpec{Permissions: perms(true, false)},
			Egress: v1alpha1.EgressSpec{Origins: []v1alpha1.EgressOrigin{{Name: "es", Origin: "https://search.example.com:9200",
				Credential: &v1alpha1.CredentialBinding{
					SecretRef: &v1alpha1.SecretKeyRef{Name: "es-key", Key: "value"}, In: "header", Name: "X-Api-Key", Format: "{{value}}",
					RelationLock: v1alpha1.RelationLock{AdminRelate: ptr(true)},
				}}}},
		}),
		// Credentials per origin (docs/00 §31): two origins with their own
		// credential, one without.
		"connection-origin-credentials": rec(core.KindConnection, "0b0c1d2e-0000-4000-8000-00000000000c", "github-multi", &v1alpha1.ConnectionSpec{
			CommonSpec: v1alpha1.CommonSpec{Permissions: perms(true, false)},
			Egress: v1alpha1.EgressSpec{Origins: []v1alpha1.EgressOrigin{
				{Name: "api", Origin: "https://api.github.com", Rules: []v1alpha1.EgressRule{
					{ID: "r1", Path: "/repos", Methods: []v1alpha1.HTTPMethod{"GET"}},
				}, Credential: &v1alpha1.CredentialBinding{
					CredentialRef: ref(idCred2), In: "header", Name: "Authorization", Format: "Bearer {{value}}",
					RelationLock: v1alpha1.RelationLock{AdminRelate: ptr(true)},
				}},
				{Name: "raw", Origin: "https://raw.githubusercontent.com"},
				{Name: "search", Origin: "https://search.example.com:9200", Credential: &v1alpha1.CredentialBinding{
					SecretRef: &v1alpha1.SecretKeyRef{Name: "es-key", Key: "value"}, In: "query", Name: "api_key", Format: "{{value}}",
				}},
			}},
		}),
		"gitrepository": rec(core.KindGitRepository, idGitRepo, "widgets-repo", &v1alpha1.GitRepositorySpec{
			CommonSpec: v1alpha1.CommonSpec{Permissions: perms(true, false)},
			URL:        "https://github.com/example/widgets.git",
			Auth: &v1alpha1.GitAuth{
				CredentialRef: ref(idCred2), Scheme: "basic", Username: "x-access-token",
			},
		}),
		"prompt": rec(core.KindPrompt, idPrompt, "base-rules", &v1alpha1.PromptSpec{
			CommonSpec: v1alpha1.CommonSpec{Permissions: perms(false, false)},
			Text:       "You are a careful reviewer.\n\n- Check tests.\n- Check docs: \"yes\" or 'no'.\n",
		}),
		"credential": rec(core.KindCredential, idCredential, "anthropic-api-key", &v1alpha1.CredentialSpec{
			CommonSpec: v1alpha1.CommonSpec{Permissions: perms(true, false)},
			Type:       v1alpha1.CredentialTypeAPIKey,
			Source: v1alpha1.CredentialSource{RemoteRef: v1alpha1.CredentialRemoteRef{
				StoreRef: v1alpha1.SecretStoreRef{Kind: "ClusterSecretStore", Name: "vault"},
				Key:      "adc/credentials/" + idCredential,
			}},
			ValueVersion: 3,
		}),
		"endpoint-webhook": rec(core.KindEndpoint, idEndpoint, "github", &v1alpha1.EndpointSpec{
			CommonSpec:    v1alpha1.CommonSpec{Permissions: perms(true, false)},
			Type:          v1alpha1.EndpointTypeWebhook,
			CredentialRef: ref(idCred2),
			Internal:      true,
			External:      true,
			Webhook: &v1alpha1.WebhookEndpointSpec{
				ExternalConfigURL: "https://github.com/example/widgets/settings/hooks",
				Payload:           v1alpha1.WebhookPayload{IncludeHeaders: []string{"X-GitHub-Event"}, Preamble: "A GitHub event:"},
			},
		}),
		"endpoint-bearer": rec(core.KindEndpoint, idEndpoint2, "api", &v1alpha1.EndpointSpec{
			CommonSpec: v1alpha1.CommonSpec{Permissions: perms(true, true)},
			Type:       v1alpha1.EndpointTypeBearerToken,
			SecretRef:  &v1alpha1.SecretKeyRef{Name: "api-token", Key: "token"},
			Internal:   true,
			External:   true,
		}),
	}
}

func modelFieldsAB() map[string]apiextensionsv1.JSON {
	m := map[string]apiextensionsv1.JSON{}
	m["maxTokens"] = apiextensionsv1.JSON{Raw: []byte(`8192`)}
	m["promptCaching"] = apiextensionsv1.JSON{Raw: []byte(`true`)}
	m["cacheTTL"] = apiextensionsv1.JSON{Raw: []byte(`"5m"`)}
	m["temperature"] = apiextensionsv1.JSON{Raw: []byte(`"0.2"`)}
	m["defaultHeaders"] = apiextensionsv1.JSON{Raw: []byte(`{"X-B":"2","X-A":"1"}`)}
	return m
}

func modelFieldsBA() map[string]apiextensionsv1.JSON {
	m := map[string]apiextensionsv1.JSON{}
	m["defaultHeaders"] = apiextensionsv1.JSON{Raw: []byte(`{"X-A":"1","X-B":"2"}`)}
	m["temperature"] = apiextensionsv1.JSON{Raw: []byte(`"0.2"`)}
	m["cacheTTL"] = apiextensionsv1.JSON{Raw: []byte(`"5m"`)}
	m["promptCaching"] = apiextensionsv1.JSON{Raw: []byte(`true`)}
	m["maxTokens"] = apiextensionsv1.JSON{Raw: []byte(`8192`)}
	return m
}
