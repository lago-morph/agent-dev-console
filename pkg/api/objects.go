package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/objectstore"
	"github.com/lago-morph/agent-dev-console/pkg/storage"
	"github.com/lago-morph/agent-dev-console/pkg/storage/graph"
)

// refPath is one place in a kind's spec that holds a reference to another
// console object: stored as {id} (docs/05 §2.3, LocalObjectRef), shown by
// the API as {name} (api/openapi.yaml NameRef / WorkerRef). A segment
// ending in [] is a list whose items are walked.
type refPath struct {
	path []string
	kind core.Kind
}

// refPaths lists the references of every kind (docs/05 §1.3 AS-1…AS-12).
var refPaths = map[core.Kind][]refPath{
	core.KindWorker: {
		{[]string{"systemPrompt[]", "promptRef"}, core.KindPrompt},
		{[]string{"modelRefs[]"}, core.KindModel},
		{[]string{"connectionRefs[]"}, core.KindConnection},
		{[]string{"gitRepositoryRefs[]"}, core.KindGitRepository},
		{[]string{"endpointRefs[]"}, core.KindEndpoint},
	},
	core.KindModel:         {{[]string{"credentialRef"}, core.KindCredential}},
	core.KindConnection:    {{[]string{"credential", "credentialRef"}, core.KindCredential}},
	core.KindGitRepository: {{[]string{"auth", "credentialRef"}, core.KindCredential}},
	core.KindEndpoint:      {{[]string{"credentialRef"}, core.KindCredential}},
}

// walkRefs calls fn with every reference object ({id} or {name}) found at
// path in v.
func walkRefs(v any, path []string, fn func(map[string]any)) {
	m, ok := v.(map[string]any)
	if !ok {
		return
	}
	if len(path) == 0 {
		fn(m)
		return
	}
	key, list := strings.CutSuffix(path[0], "[]")
	child, ok := m[key]
	if !ok {
		return
	}
	if !list {
		walkRefs(child, path[1:], fn)
		return
	}
	items, _ := child.([]any)
	for _, it := range items {
		walkRefs(it, path[1:], fn)
	}
}

// tree is one snapshot with the object graph built from its stored objects
// (pkg/storage/graph): names, flags, associations, referrers and the
// in-use rule are computed the same way for every ObjectStore
// implementation.
type tree struct {
	snap objectstore.Snapshot
	g    *graph.Graph
	meta map[core.ObjectRef]objectstore.GitMeta
}

// storedOf returns the storage object behind a snapshot object: the object
// itself (the real store's view implements storage.Object) or what it
// wraps (graph objects).
func storedOf(o core.Object) (storage.Object, bool) {
	switch v := o.(type) {
	case storage.Object:
		return v, true
	case interface{ Stored() storage.Object }:
		return v.Stored(), true
	}
	return nil, false
}

func newTree(s objectstore.Snapshot) (*tree, error) {
	t := &tree{snap: s, meta: map[core.ObjectRef]objectstore.GitMeta{}}
	var objs []storage.Object
	for _, kind := range storage.Kinds {
		for _, e := range s.List(kind) {
			if e.Object == nil || e.Error != nil {
				continue
			}
			so, ok := storedOf(e.Object)
			if !ok {
				return nil, fmt.Errorf("api: %s %q of type %T has no stored object", kind, e.Object.Ref().Name, e.Object)
			}
			objs = append(objs, so)
			t.meta[e.Object.Ref()] = e.Meta
		}
	}
	t.g = graph.New(objs)
	return t, nil
}

// get returns the graph view and the stored object of ref.
func (t *tree) get(ref core.ObjectRef) (core.Object, storage.Object, bool) {
	o, ok := t.g.Get(ref)
	if !ok {
		return nil, nil, false
	}
	so, ok := t.g.Stored(ref)
	return o, so, ok
}

// apiSpec returns the API form of a stored spec: references by name instead
// of id, spec.permissions with both flags written out, and without what
// the API never shows (Credential spec.source, R0 decision 8).
func (t *tree) apiSpec(kind core.Kind, so storage.Object, flags core.Flags) (json.RawMessage, error) {
	data, err := json.Marshal(so.SpecAny())
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var spec map[string]any
	if err := dec.Decode(&spec); err != nil {
		return nil, err
	}
	for _, rp := range refPaths[kind] {
		walkRefs(spec, rp.path, func(m map[string]any) {
			id, _ := m["id"].(string)
			delete(m, "id")
			name, ok := t.g.NameOf(rp.kind, id)
			if !ok {
				name = id // dangling reference of an out-of-band edit: show the id
			}
			m["name"] = name
		})
	}
	spec["permissions"] = map[string]any{"adminEdit": flags.AdminEdit, "adminConnect": flags.AdminConnect}
	if kind == core.KindCredential {
		delete(spec, "source")
	}
	return json.Marshal(spec)
}

// object is a console object the API hands to the ObjectStore: the stored
// object (encoded by the store's codec) together with its kind-agnostic
// view (Ref, Flags, Associations) computed by the graph of the tree it is
// written into. It implements core.Object and storage.Object, as
// objectstore.ChangeSet.Upserts requires.
type object struct {
	*storage.Record
	view core.Object
}

var (
	_ core.Object    = (*object)(nil)
	_ storage.Object = (*object)(nil)
)

// newObject returns the object of rec with its view in g (which must
// contain rec).
func newObject(g *graph.Graph, rec *storage.Record) (*object, error) {
	v, ok := g.Get(core.ObjectRef{Kind: rec.Kind, Name: rec.Name})
	if !ok {
		return nil, fmt.Errorf("api: %s %q is not in its tree", rec.Kind, rec.Name)
	}
	return &object{Record: rec, view: v}, nil
}

// Ref implements core.Object.
func (o *object) Ref() core.ObjectRef { return o.view.Ref() }

// Flags implements core.Object.
func (o *object) Flags() core.Flags { return o.view.Flags() }

// Associations implements core.Object.
func (o *object) Associations() []core.Association { return o.view.Associations() }

// Stored returns the stored object.
func (o *object) Stored() storage.Object { return o.Record }

// DeepCopyObject implements core.Object; the spec is copied too.
func (o *object) DeepCopyObject() core.Object {
	rec := *o.Record
	rec.Spec = copySpec(o.Kind, o.Spec)
	if o.Annotations != nil {
		rec.Annotations = make(map[string]string, len(o.Annotations))
		for k, v := range o.Annotations {
			rec.Annotations[k] = v
		}
	}
	return &object{Record: &rec, view: o.view.DeepCopyObject()}
}

// copySpec deep-copies a v1alpha1 spec through JSON.
func copySpec(kind core.Kind, spec any) any {
	data, err := json.Marshal(spec)
	if err != nil {
		panic(fmt.Sprintf("api: copy %s spec: %v", kind, err))
	}
	out := storage.NewSpec(kind)
	if err := json.Unmarshal(data, out); err != nil {
		panic(fmt.Sprintf("api: copy %s spec: %v", kind, err))
	}
	return out
}
