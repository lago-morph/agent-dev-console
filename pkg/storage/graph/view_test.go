package graph_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/storage"
	"github.com/lago-morph/agent-dev-console/pkg/storage/graph"
)

// names is the store's name-by-id lookup over a tree.
func names(objs []storage.Object) func(core.Kind, string) (string, bool) {
	m := map[[2]string]string{}
	for _, o := range objs {
		m[[2]string{string(o.GetKind()), o.GetID()}] = o.GetName()
	}
	return func(k core.Kind, id string) (string, bool) {
		n, ok := m[[2]string{string(k), id}]
		return n, ok
	}
}

// TestViewAssociations: per object, View gives the associations of the
// whole-tree index (AS-1..AS-12, ids resolved to names; see
// TestAssociations for the expected values) and is the storage.Object it
// was built from.
func TestViewAssociations(t *testing.T) {
	objs := tree()
	g := graph.New(objs)
	for _, o := range objs {
		v, err := graph.View(o, names(objs))
		if err != nil {
			t.Fatalf("%s %s: %v", o.GetKind(), o.GetName(), err)
		}
		want := mustGet(t, g, v.Ref())
		if v.Ref() != (core.ObjectRef{Kind: o.GetKind(), Name: o.GetName()}) {
			t.Errorf("Ref = %v", v.Ref())
		}
		if !reflect.DeepEqual(v.Associations(), want.Associations()) || v.Flags() != want.Flags() {
			t.Errorf("%v: %+v %+v, want %+v %+v", v.Ref(), v.Flags(), v.Associations(), want.Flags(), want.Associations())
		}
		so, ok := v.(storage.Object)
		if !ok {
			t.Fatalf("%v: view is not a storage.Object", v.Ref())
		}
		if so.GetID() != o.GetID() || so.GetName() != o.GetName() || so.GetKind() != o.GetKind() ||
			so.GetSchemaVersion() != o.GetSchemaVersion() || so.SpecAny() != o.SpecAny() {
			t.Errorf("%v: storage.Object fields differ", v.Ref())
		}
	}
}

// TestViewFlags: Flags are spec.permissions, per kind.
func TestViewFlags(t *testing.T) {
	p := v1alpha1.CommonSpec{Permissions: v1alpha1.Permissions{AdminEdit: ptr(false), AdminConnect: ptr(true)}}
	specs := map[core.Kind]any{
		core.KindWorker:        &v1alpha1.WorkerSpec{CommonSpec: p},
		core.KindModel:         &v1alpha1.ModelSpec{CommonSpec: p},
		core.KindConnection:    &v1alpha1.ConnectionSpec{CommonSpec: p},
		core.KindGitRepository: &v1alpha1.GitRepositorySpec{CommonSpec: p},
		core.KindPrompt:        &v1alpha1.PromptSpec{CommonSpec: p},
		core.KindCredential:    &v1alpha1.CredentialSpec{CommonSpec: p},
		core.KindEndpoint:      &v1alpha1.EndpointSpec{CommonSpec: p},
	}
	for _, kind := range storage.Kinds {
		v, err := graph.View(rec(kind, idWorker, "x", specs[kind]), names(nil))
		if err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		if v.Flags() != (core.Flags{AdminConnect: true}) {
			t.Errorf("%s: Flags = %+v", kind, v.Flags())
		}
	}
}

// An id the lookup does not know keeps an empty target name.
func TestViewUnknownID(t *testing.T) {
	v, err := graph.View(rec(core.KindModel, idModel, "alpha", &v1alpha1.ModelSpec{CredentialRef: lref(idCred)}), names(nil))
	if err != nil {
		t.Fatal(err)
	}
	if a := v.Associations(); len(a) != 1 || a[0].Target != (core.ObjectRef{Kind: core.KindCredential}) {
		t.Errorf("associations %+v", a)
	}
}

func TestViewRejectsSpecType(t *testing.T) {
	for _, o := range []storage.Object{
		rec(core.KindModel, idModel, "alpha", &v1alpha1.PromptSpec{}),
		rec(core.KindModel, idModel, "alpha", v1alpha1.ModelSpec{}),
		rec("Thing", idModel, "alpha", &v1alpha1.ModelSpec{}),
		nil,
	} {
		if _, err := graph.View(o, names(nil)); err == nil {
			t.Errorf("View(%v) = nil error", o)
		}
	}
}

// DeepCopyObject copies the stored spec too.
func TestViewDeepCopy(t *testing.T) {
	objs := tree()
	orig := objs[0]
	orig.(*storage.Record).Annotations = map[string]string{"a": "b"}
	v, err := graph.View(orig, names(objs))
	if err != nil {
		t.Fatal(err)
	}
	c := v.DeepCopyObject()
	cs := c.(storage.Object)
	if !reflect.DeepEqual(cs.SpecAny(), orig.SpecAny()) || !reflect.DeepEqual(c.Associations(), v.Associations()) ||
		!reflect.DeepEqual(cs.GetAnnotations(), orig.GetAnnotations()) || cs.GetID() != orig.GetID() {
		t.Fatalf("copy differs: %+v", cs)
	}
	cs.SpecAny().(*v1alpha1.WorkerSpec).ModelRefs[0].ID = "changed"
	*cs.SpecAny().(*v1alpha1.WorkerSpec).SystemPrompt[0].Text = "changed"
	cs.GetAnnotations()["a"] = "changed"
	s := orig.SpecAny().(*v1alpha1.WorkerSpec)
	if s.ModelRefs[0].ID == "changed" || strings.Contains(*s.SystemPrompt[0].Text, "changed") || orig.GetAnnotations()["a"] != "b" {
		t.Error("copy shares the stored object")
	}
}
