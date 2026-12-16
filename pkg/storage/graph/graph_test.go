package graph_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
	"github.com/lago-morph/agent-dev-console/pkg/storage"
	"github.com/lago-morph/agent-dev-console/pkg/storage/graph"
)

const (
	idWorker   = "00000000-0000-4000-8000-000000000001"
	idIdle     = "00000000-0000-4000-8000-000000000002"
	idModel    = "00000000-0000-4000-8000-000000000003"
	idModel2   = "00000000-0000-4000-8000-000000000004"
	idConn     = "00000000-0000-4000-8000-000000000005"
	idConn2    = "00000000-0000-4000-8000-000000000006"
	idRepo     = "00000000-0000-4000-8000-000000000007"
	idRepo2    = "00000000-0000-4000-8000-000000000008"
	idPrompt   = "00000000-0000-4000-8000-000000000009"
	idCred     = "00000000-0000-4000-8000-00000000000a"
	idCredFree = "00000000-0000-4000-8000-00000000000b"
	idEndpoint = "00000000-0000-4000-8000-00000000000c"
	idEpOpen   = "00000000-0000-4000-8000-00000000000d"
	idEpSecret = "00000000-0000-4000-8000-00000000000e"
)

func ptr[T any](v T) *T { return &v }

func rec(kind core.Kind, id, name string, spec any) storage.Object {
	return &storage.Record{Kind: kind, ID: id, Name: name, SchemaVersion: storage.SchemaV1Alpha1, Spec: spec}
}

func wref(id string, locked bool) v1alpha1.WorkerRef {
	r := v1alpha1.WorkerRef{LocalObjectRef: v1alpha1.LocalObjectRef{ID: id}}
	if locked {
		r.AdminRelate = ptr(true)
	}
	return r
}

func lref(id string) *v1alpha1.LocalObjectRef { return &v1alpha1.LocalObjectRef{ID: id} }

// tree is one of each relation: AS-1..AS-7, AS-9, AS-11, AS-12, plus
// secretRef slots and inline text, plus objects without relations.
func tree() []storage.Object {
	text := "Be brief."
	return []storage.Object{
		rec(core.KindWorker, idWorker, "review", &v1alpha1.WorkerSpec{
			CommonSpec: v1alpha1.CommonSpec{Permissions: v1alpha1.Permissions{AdminEdit: ptr(true), AdminConnect: ptr(false)}},
			SystemPrompt: []v1alpha1.PromptChainItem{
				{Text: &text, RelationLock: v1alpha1.RelationLock{AdminRelate: ptr(true)}},
				{PromptRef: lref(idPrompt)},
			},
			ModelRefs:         []v1alpha1.WorkerRef{wref(idModel2, false), wref(idModel, true)},
			ConnectionRefs:    []v1alpha1.WorkerRef{wref(idConn, false)},
			GitRepositoryRefs: []v1alpha1.WorkerRef{wref(idRepo, false)},
			EndpointRefs:      []v1alpha1.WorkerRef{wref(idEndpoint, false)},
		}),
		rec(core.KindWorker, idIdle, "idle", &v1alpha1.WorkerSpec{}),
		rec(core.KindModel, idModel, "alpha", &v1alpha1.ModelSpec{CredentialRef: lref(idCred), CredentialAdminRelate: ptr(true)}),
		rec(core.KindModel, idModel2, "beta", &v1alpha1.ModelSpec{SecretRef: &v1alpha1.SecretKeyRef{Name: "s", Key: "k"}}),
		rec(core.KindConnection, idConn, "github", &v1alpha1.ConnectionSpec{Egress: v1alpha1.EgressSpec{Origins: []v1alpha1.EgressOrigin{
			{Name: "api", Origin: "https://api.github.com", Credential: &v1alpha1.CredentialBinding{
				CredentialRef: lref(idCred), In: "header", Name: "Authorization", Format: "Bearer {{value}}",
				RelationLock: v1alpha1.RelationLock{AdminRelate: ptr(true)},
			}}}}}),
		rec(core.KindConnection, idConn2, "search", &v1alpha1.ConnectionSpec{Egress: v1alpha1.EgressSpec{Origins: []v1alpha1.EgressOrigin{
			{Name: "es", Origin: "https://search.example.com", Credential: &v1alpha1.CredentialBinding{
				SecretRef: &v1alpha1.SecretKeyRef{Name: "es", Key: "v"}, In: "header", Name: "X-Key", Format: "{{value}}",
			}}}}}),
		rec(core.KindGitRepository, idRepo, "widgets", &v1alpha1.GitRepositorySpec{URL: "https://x/a", Auth: &v1alpha1.GitAuth{
			CredentialRef: lref(idCred), Scheme: "basic", Username: "x-access-token",
		}}),
		rec(core.KindGitRepository, idRepo2, "public", &v1alpha1.GitRepositorySpec{URL: "https://x/b"}),
		rec(core.KindPrompt, idPrompt, "base", &v1alpha1.PromptSpec{Text: "x"}),
		rec(core.KindCredential, idCred, "token", &v1alpha1.CredentialSpec{}),
		rec(core.KindCredential, idCredFree, "unused", &v1alpha1.CredentialSpec{}),
		rec(core.KindEndpoint, idEndpoint, "hooks", &v1alpha1.EndpointSpec{Type: "webhook", CredentialRef: lref(idCred)}),
		rec(core.KindEndpoint, idEpOpen, "open", &v1alpha1.EndpointSpec{Type: "open"}),
		rec(core.KindEndpoint, idEpSecret, "api", &v1alpha1.EndpointSpec{Type: "bearer-token", SecretRef: &v1alpha1.SecretKeyRef{Name: "t", Key: "k"}, CredentialAdminRelate: ptr(true)}),
	}
}

func r(kind core.Kind, name string) core.ObjectRef { return core.ObjectRef{Kind: kind, Name: name} }

// One case per AS id (docs/05 §1.3).
func TestAssociations(t *testing.T) {
	g := graph.New(tree())
	worker := r(core.KindWorker, "review")
	got := mustGet(t, g, worker).Associations()
	want := []core.Association{
		{Source: worker, Role: "promptChain[0]", AS: "AS-2", Attrs: map[string]string{"text": "Be brief."}, AdminRelate: true},
		{Source: worker, Target: r(core.KindPrompt, "base"), Role: "promptChain[1]", AS: "AS-1"},
		{Source: worker, Target: r(core.KindModel, "alpha"), Role: "model", AS: "AS-3", AdminRelate: true},
		{Source: worker, Target: r(core.KindModel, "beta"), Role: "model", AS: "AS-3"},
		{Source: worker, Target: r(core.KindConnection, "github"), Role: "connection", AS: "AS-4"},
		{Source: worker, Target: r(core.KindGitRepository, "widgets"), Role: "gitRepository", AS: "AS-5"},
		{Source: worker, Target: r(core.KindEndpoint, "hooks"), Role: "endpoint", AS: "AS-11"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Worker associations\n%+v\nwant\n%+v", got, want)
	}
	cred := r(core.KindCredential, "token")
	for _, tc := range []struct {
		ref  core.ObjectRef
		want []core.Association
	}{
		{r(core.KindModel, "alpha"), []core.Association{{Target: cred, Role: "credential.inference", AS: "AS-6", AdminRelate: true}}},
		{r(core.KindModel, "beta"), []core.Association{{Role: "credential.inference", AS: "AS-6", Attrs: map[string]string{"secretRef": "s/k"}}}},
		{r(core.KindConnection, "github"), []core.Association{{Target: cred, Role: "credential.connection[api]", AS: "AS-7", AdminRelate: true,
			Attrs: map[string]string{"in": "header", "name": "Authorization", "format": "Bearer {{value}}"}}}},
		{r(core.KindGitRepository, "widgets"), []core.Association{{Target: cred, Role: "credential.gitRepository", AS: "AS-9",
			Attrs: map[string]string{"scheme": "basic", "username": "x-access-token", "headerName": "", "format": ""}}}},
		{r(core.KindGitRepository, "public"), nil},
		{r(core.KindEndpoint, "hooks"), []core.Association{{Target: cred, Role: "credential.endpoint", AS: "AS-12"}}},
		{r(core.KindEndpoint, "api"), []core.Association{{Role: "credential.endpoint", AS: "AS-12", AdminRelate: true, Attrs: map[string]string{"secretRef": "t/k"}}}},
		{r(core.KindEndpoint, "open"), nil},
		{r(core.KindPrompt, "base"), nil},
		{cred, nil},
	} {
		for i := range tc.want {
			tc.want[i].Source = tc.ref
		}
		got := mustGet(t, g, tc.ref).Associations()
		if len(got) == 0 && len(tc.want) == 0 {
			continue
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%v: %+v\nwant %+v", tc.ref, got, tc.want)
		}
	}
	if f := mustGet(t, g, worker).Flags(); f != (core.Flags{AdminEdit: true}) {
		t.Errorf("flags %+v", f)
	}
	// Associations returns copies.
	a := mustGet(t, g, worker).Associations()
	a[0].Attrs["text"] = "changed"
	if mustGet(t, g, worker).Associations()[0].Attrs["text"] != "Be brief." {
		t.Error("Associations shares Attrs")
	}
}

func mustGet(t *testing.T, g *graph.Graph, ref core.ObjectRef) core.Object {
	t.Helper()
	o, ok := g.Get(ref)
	if !ok {
		t.Fatalf("%v not found", ref)
	}
	return o
}

// Every relation makes both ends in use; inline text and secretRef do not
// (DM-INV-44, docs/00 §20.3).
func TestInUse(t *testing.T) {
	g := graph.New(tree())
	for _, tc := range []struct {
		ref                 core.ObjectRef
		contains, referrers []core.ObjectRef
	}{
		{r(core.KindWorker, "review"), []core.ObjectRef{
			r(core.KindConnection, "github"), r(core.KindEndpoint, "hooks"), r(core.KindGitRepository, "widgets"),
			r(core.KindModel, "alpha"), r(core.KindModel, "beta"), r(core.KindPrompt, "base"),
		}, nil},
		{r(core.KindModel, "alpha"), []core.ObjectRef{r(core.KindCredential, "token")}, []core.ObjectRef{r(core.KindWorker, "review")}},
		{r(core.KindModel, "beta"), nil, []core.ObjectRef{r(core.KindWorker, "review")}},
		{r(core.KindCredential, "token"), nil, []core.ObjectRef{
			r(core.KindConnection, "github"), r(core.KindEndpoint, "hooks"), r(core.KindGitRepository, "widgets"), r(core.KindModel, "alpha"),
		}},
		{r(core.KindPrompt, "base"), nil, []core.ObjectRef{r(core.KindWorker, "review")}},
		{r(core.KindEndpoint, "hooks"), []core.ObjectRef{r(core.KindCredential, "token")}, []core.ObjectRef{r(core.KindWorker, "review")}},
		{r(core.KindConnection, "github"), []core.ObjectRef{r(core.KindCredential, "token")}, []core.ObjectRef{r(core.KindWorker, "review")}},
		{r(core.KindGitRepository, "widgets"), []core.ObjectRef{r(core.KindCredential, "token")}, []core.ObjectRef{r(core.KindWorker, "review")}},
	} {
		err := g.InUse(tc.ref)
		var iu *errs.InUseError
		if !errors.As(err, &iu) {
			t.Errorf("%v: InUse = %v, want *errs.InUseError", tc.ref, err)
			continue
		}
		if !reflect.DeepEqual(iu.Contains, tc.contains) || !reflect.DeepEqual(iu.Referrers, tc.referrers) {
			t.Errorf("%v: contains %v referrers %v, want %v %v", tc.ref, iu.Contains, iu.Referrers, tc.contains, tc.referrers)
		}
	}
	// Not in use: no relations, or only inline text / secretRef slots.
	for _, ref := range []core.ObjectRef{
		r(core.KindWorker, "idle"), r(core.KindConnection, "search"), r(core.KindGitRepository, "public"),
		r(core.KindCredential, "unused"), r(core.KindEndpoint, "open"), r(core.KindEndpoint, "api"),
	} {
		if err := g.InUse(ref); err != nil {
			t.Errorf("%v: InUse = %v, want nil", ref, err)
		}
	}
}

// The hidden id is stable across a rename: references still resolve and
// only the name changes (DM-INV-43).
func TestRenameKeepsID(t *testing.T) {
	objs := tree()
	for _, o := range objs {
		if o.GetID() == idModel {
			o.(*storage.Record).Name = "alpha-2"
		}
	}
	g := graph.New(objs)
	if id, ok := g.IDOf(core.KindModel, "alpha-2"); !ok || id != idModel {
		t.Errorf("IDOf(alpha-2) = %q %v", id, ok)
	}
	if _, ok := g.IDOf(core.KindModel, "alpha"); ok {
		t.Error("old name still resolves")
	}
	if n, ok := g.NameOf(core.KindModel, idModel); !ok || n != "alpha-2" {
		t.Errorf("NameOf = %q", n)
	}
	refs := g.Referrers(r(core.KindModel, "alpha-2"))
	if !reflect.DeepEqual(refs, []core.ObjectRef{r(core.KindWorker, "review")}) {
		t.Errorf("Referrers = %v", refs)
	}
	if w, m, ok := g.RuntimeAgentOwner("review-alpha-2"); !ok || w != "review" || m != "alpha-2" {
		t.Errorf("RuntimeAgentOwner = %q %q %v", w, m, ok)
	}
	if _, _, ok := g.RuntimeAgentOwner("review-alpha"); ok {
		t.Error("old Runtime Agent id still resolves")
	}
}

func TestRuntimeAgentIndex(t *testing.T) {
	// Worker a-b + Model c and Worker a + Model b-c give the same id; the
	// first Worker in name order owns it (the clash is DM-INV-05's).
	objs := []storage.Object{
		rec(core.KindWorker, idWorker, "a-b", &v1alpha1.WorkerSpec{ModelRefs: []v1alpha1.WorkerRef{wref(idModel, false)}}),
		rec(core.KindWorker, idIdle, "a", &v1alpha1.WorkerSpec{ModelRefs: []v1alpha1.WorkerRef{wref(idModel2, false)}}),
		rec(core.KindModel, idModel, "c", &v1alpha1.ModelSpec{}),
		rec(core.KindModel, idModel2, "b-c", &v1alpha1.ModelSpec{}),
	}
	g := graph.New(objs)
	if w, m, ok := g.RuntimeAgentOwner("a-b-c"); !ok || w != "a" || m != "b-c" {
		t.Errorf("RuntimeAgentOwner(a-b-c) = %q %q %v", w, m, ok)
	}
	if _, _, ok := g.RuntimeAgentOwner("a-c"); ok {
		t.Error("a-c resolves")
	}
	g2 := graph.New(tree())
	if got := g2.Subscribers("hooks"); !reflect.DeepEqual(got, []string{"review"}) {
		t.Errorf("Subscribers = %v", got)
	}
	if got := g2.List(core.KindWorker); len(got) != 2 || got[0].Ref().Name != "idle" {
		t.Errorf("List = %v", got)
	}
}

func TestDanglingReference(t *testing.T) {
	g := graph.New([]storage.Object{
		rec(core.KindModel, idModel, "alpha", &v1alpha1.ModelSpec{CredentialRef: lref(idCredFree)}),
	})
	a := mustGet(t, g, r(core.KindModel, "alpha")).Associations()
	if len(a) != 1 || a[0].Target != (core.ObjectRef{Kind: core.KindCredential}) {
		t.Errorf("associations %+v", a)
	}
	if err := g.InUse(r(core.KindModel, "alpha")); err != nil {
		t.Errorf("InUse = %v", err)
	}
}

// TestConnectionOriginCredentialAssociations: one AS-7 association per
// origin with a credential, role credential.connection[<origin>], attrs
// in/name/format (+ secretRef), Admin relate from the origin's binding; an
// origin without credential has none. A Credential picked on two origins
// lists the Connection once as referrer (docs/00 §31; decision log
// adc-2l2.1 items 4, 11).
func TestConnectionOriginCredentialAssociations(t *testing.T) {
	conn := r(core.KindConnection, "github")
	cred := r(core.KindCredential, "token")
	g := graph.New([]storage.Object{
		rec(core.KindCredential, idCred, "token", &v1alpha1.CredentialSpec{}),
		rec(core.KindConnection, idConn, "github", &v1alpha1.ConnectionSpec{Egress: v1alpha1.EgressSpec{Origins: []v1alpha1.EgressOrigin{
			{Name: "api", Origin: "https://api.github.com", Credential: &v1alpha1.CredentialBinding{
				CredentialRef: lref(idCred), In: "header", Name: "Authorization", Format: "Bearer {{value}}",
				RelationLock: v1alpha1.RelationLock{AdminRelate: ptr(true)},
			}},
			{Name: "public", Origin: "https://raw.githubusercontent.com"},
			{Name: "uploads", Origin: "https://uploads.github.com", Credential: &v1alpha1.CredentialBinding{
				CredentialRef: lref(idCred), In: "query", Name: "access_token", Format: "{{value}}",
			}},
			{Name: "es", Origin: "https://search.example.com", Credential: &v1alpha1.CredentialBinding{
				SecretRef: &v1alpha1.SecretKeyRef{Name: "es", Key: "v"}, In: "header", Name: "X-Key", Format: "{{value}}",
			}},
		}}}),
	})
	want := []core.Association{
		{Source: conn, Target: cred, Role: "credential.connection[api]", AS: "AS-7", AdminRelate: true,
			Attrs: map[string]string{"in": "header", "name": "Authorization", "format": "Bearer {{value}}"}},
		{Source: conn, Target: cred, Role: "credential.connection[uploads]", AS: "AS-7",
			Attrs: map[string]string{"in": "query", "name": "access_token", "format": "{{value}}"}},
		{Source: conn, Role: "credential.connection[es]", AS: "AS-7",
			Attrs: map[string]string{"in": "header", "name": "X-Key", "format": "{{value}}", "secretRef": "es/v"}},
	}
	if got := mustGet(t, g, conn).Associations(); !reflect.DeepEqual(got, want) {
		t.Errorf("associations\n%+v\nwant\n%+v", got, want)
	}
	if got := graph.OriginCredentialRole("api"); got != "credential.connection[api]" {
		t.Errorf("OriginCredentialRole = %q", got)
	}
	if got := g.Referrers(cred); !reflect.DeepEqual(got, []core.ObjectRef{conn}) {
		t.Errorf("Referrers(token) = %v, want [%v] once", got, conn)
	}
	var iu *errs.InUseError
	if err := g.InUse(cred); !errors.As(err, &iu) || !reflect.DeepEqual(iu.Referrers, []core.ObjectRef{conn}) {
		t.Errorf("InUse(token) = %v, want referrer %v", err, conn)
	}
	if got := g.Contains(conn); !reflect.DeepEqual(got, []core.ObjectRef{cred}) {
		t.Errorf("Contains(github) = %v", got)
	}
}
