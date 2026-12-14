package api

import (
	"context"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/objectstore"
	"github.com/lago-morph/agent-dev-console/pkg/storage"
	"github.com/lago-morph/agent-dev-console/pkg/storage/graph"
)

// Fixture objects (after docs/08 §4, Anthropic only): ids are fixed so that
// tests can tell ids from names.
const (
	idCredKey   = "11111111-1111-4111-8111-000000000001"
	idCredToken = "11111111-1111-4111-8111-000000000002"
	idModel     = "11111111-1111-4111-8111-000000000003"
	idPrompt    = "11111111-1111-4111-8111-000000000004"
	idConn      = "11111111-1111-4111-8111-000000000005"
	idRepo      = "11111111-1111-4111-8111-000000000006"
	idEndpoint  = "11111111-1111-4111-8111-000000000007"
	idWorker    = "11111111-1111-4111-8111-000000000008"
	idEndpoint2 = "11111111-1111-4111-8111-000000000009"
)

func yes() *bool { return ptr(true) }

func perms(adminEdit, adminConnect bool) v1alpha1.Permissions {
	return v1alpha1.Permissions{AdminEdit: ptr(adminEdit), AdminConnect: ptr(adminConnect)}
}

func rec(kind core.Kind, id, name string, spec any) *storage.Record {
	return &storage.Record{Kind: kind, ID: id, Name: name, SchemaVersion: storage.SchemaV1Alpha1, Spec: spec}
}

func ref(id string) *v1alpha1.LocalObjectRef { return &v1alpha1.LocalObjectRef{ID: id} }

func wref(id string, locked bool) v1alpha1.WorkerRef {
	r := v1alpha1.WorkerRef{LocalObjectRef: v1alpha1.LocalObjectRef{ID: id}}
	if locked {
		r.AdminRelate = yes()
	}
	return r
}

// baseline returns one object of every kind; Worker review uses all of
// them, Endpoint ep-off is unused.
func baseline() []*storage.Record {
	text := "Answer briefly."
	return []*storage.Record{
		rec(core.KindCredential, idCredKey, "anthropic-key", &v1alpha1.CredentialSpec{
			CommonSpec: v1alpha1.CommonSpec{Description: "Anthropic API key", Permissions: perms(true, false)},
			Type:       v1alpha1.CredentialTypeAPIKey,
			Source: v1alpha1.CredentialSource{RemoteRef: v1alpha1.CredentialRemoteRef{
				StoreRef: v1alpha1.SecretStoreRef{Kind: "ClusterSecretStore", Name: "vault"}, Key: "adc/" + idCredKey}},
			ValueVersion: 1,
		}),
		rec(core.KindCredential, idCredToken, "ep-token", &v1alpha1.CredentialSpec{
			CommonSpec: v1alpha1.CommonSpec{Permissions: perms(false, false)},
			Type:       v1alpha1.CredentialTypeBearerToken,
			Source: v1alpha1.CredentialSource{RemoteRef: v1alpha1.CredentialRemoteRef{
				StoreRef: v1alpha1.SecretStoreRef{Kind: "ClusterSecretStore", Name: "vault"}, Key: "adc/" + idCredToken}},
			ValueVersion: 2,
		}),
		rec(core.KindModel, idModel, "alpha", &v1alpha1.ModelSpec{
			CommonSpec: v1alpha1.CommonSpec{Permissions: perms(true, false)},
			Provider:   "anthropic", ModelID: "claude-sonnet-4-5", BaseURL: "https://api.anthropic.com",
			CredentialRef: ref(idCredKey), CredentialAdminRelate: yes(),
		}),
		rec(core.KindPrompt, idPrompt, "base", &v1alpha1.PromptSpec{
			CommonSpec: v1alpha1.CommonSpec{Description: "Base rules", Permissions: perms(false, false)},
			Text:       "You review code.",
		}),
		rec(core.KindConnection, idConn, "github-api", &v1alpha1.ConnectionSpec{
			CommonSpec: v1alpha1.CommonSpec{Permissions: perms(true, true)},
			Egress: v1alpha1.EgressSpec{Origins: []v1alpha1.EgressOrigin{{Name: "api", Origin: "https://api.github.com",
				Rules: []v1alpha1.EgressRule{{ID: "read", Path: "/repos/**", Methods: []v1alpha1.HTTPMethod{"GET"}}}}}},
		}),
		rec(core.KindGitRepository, idRepo, "repo", &v1alpha1.GitRepositorySpec{
			CommonSpec: v1alpha1.CommonSpec{Permissions: perms(true, false)},
			URL:        "https://github.com/example/repo",
			Auth:       &v1alpha1.GitAuth{SecretRef: &v1alpha1.SecretKeyRef{Name: "git-token", Key: "token"}, Scheme: "bearer"},
		}),
		rec(core.KindEndpoint, idEndpoint, "ep-bearer", &v1alpha1.EndpointSpec{
			CommonSpec: v1alpha1.CommonSpec{Permissions: perms(true, false)},
			Type:       v1alpha1.EndpointTypeBearerToken, CredentialRef: ref(idCredToken), Internal: true, External: true,
		}),
		rec(core.KindEndpoint, idEndpoint2, "ep-off", &v1alpha1.EndpointSpec{
			CommonSpec: v1alpha1.CommonSpec{Permissions: perms(true, false)},
			Type:       v1alpha1.EndpointTypeWebhook, SecretRef: &v1alpha1.SecretKeyRef{Name: "hook", Key: "secret"},
		}),
		rec(core.KindWorker, idWorker, "review", &v1alpha1.WorkerSpec{
			CommonSpec: v1alpha1.CommonSpec{Description: "Reviews pull requests", Permissions: perms(false, false)},
			SystemPrompt: []v1alpha1.PromptChainItem{
				{PromptRef: ref(idPrompt)},
				{Text: &text, RelationLock: v1alpha1.RelationLock{AdminRelate: yes()}},
			},
			ModelRefs:         []v1alpha1.WorkerRef{wref(idModel, true)},
			ConnectionRefs:    []v1alpha1.WorkerRef{wref(idConn, false)},
			GitRepositoryRefs: []v1alpha1.WorkerRef{wref(idRepo, false)},
			EndpointRefs:      []v1alpha1.WorkerRef{wref(idEndpoint, false)},
		}),
	}
}

// seed writes recs into the harness's store in one commit and returns it.
func (h *harness) seed(recs ...*storage.Record) core.CommitSHA {
	h.t.Helper()
	ctx := context.Background()
	head, err := h.store.Head(ctx)
	if err != nil {
		h.t.Fatal(err)
	}
	res, err := h.store.Mutate(ctx, objectstore.Mutation{
		Actor: core.Principal{Subject: "bob", Role: core.RoleAdmin}, Verb: "create",
		Primary: core.ObjectRef{Kind: recs[0].Kind, Name: recs[0].Name}, BaseCommit: head.Commit(),
		Build: func(s objectstore.Snapshot) (objectstore.ChangeSet, error) {
			sos := make([]storage.Object, len(recs))
			for i, r := range recs {
				sos[i] = r
			}
			g := graph.New(sos)
			var cs objectstore.ChangeSet
			for _, r := range recs {
				o, err := newObject(g, r)
				if err != nil {
					return cs, err
				}
				cs.Upserts = append(cs.Upserts, o)
			}
			return cs, nil
		},
	})
	if err != nil {
		h.t.Fatal(err)
	}
	return res.MergeCommit
}
