package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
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
// path in v, and its JSON path below base (e.g. spec.modelRefs[0]).
func walkRefs(v any, path []string, base string, fn func(ref map[string]any, at string)) {
	m, ok := v.(map[string]any)
	if !ok {
		return
	}
	if len(path) == 0 {
		fn(m, base)
		return
	}
	key, list := strings.CutSuffix(path[0], "[]")
	child, ok := m[key]
	if !ok {
		return
	}
	if !list {
		walkRefs(child, path[1:], base+"."+key, fn)
		return
	}
	items, _ := child.([]any)
	for i, it := range items {
		walkRefs(it, path[1:], fmt.Sprintf("%s.%s[%d]", base, key, i), fn)
	}
}

// tree is the console objects of one git tree with the object graph built
// from their stored objects (pkg/storage/graph): names, flags,
// associations, referrers and the in-use rule are computed the same way for
// every ObjectStore implementation. A tree is also an objectstore.Snapshot,
// so that the tree after a change (with) can be handed to the generator.
type tree struct {
	commit core.CommitSHA
	objs   []storage.Object
	g      *graph.Graph
	meta   map[core.ObjectRef]objectstore.GitMeta
}

var _ objectstore.Snapshot = (*tree)(nil)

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
	t := &tree{commit: s.Commit(), meta: map[core.ObjectRef]objectstore.GitMeta{}}
	for _, kind := range storage.Kinds {
		for _, e := range s.List(kind) {
			if e.Object == nil || e.Error != nil {
				continue
			}
			so, ok := storedOf(e.Object)
			if !ok {
				return nil, fmt.Errorf("api: %s %q of type %T has no stored object", kind, e.Object.Ref().Name, e.Object)
			}
			t.objs = append(t.objs, so)
			t.meta[e.Object.Ref()] = e.Meta
		}
	}
	t.g = graph.New(t.objs)
	return t, nil
}

// with returns the tree after a change: the object with the id of upsert
// replaced by it (or added), and the object del removed. The result has no
// commit yet.
func (t *tree) with(upsert *storage.Record, del *core.ObjectRef) *tree {
	out := &tree{meta: t.meta}
	for _, o := range t.objs {
		if upsert != nil && o.GetKind() == upsert.Kind && o.GetID() == upsert.ID {
			continue
		}
		if del != nil && o.GetKind() == del.Kind && o.GetName() == del.Name {
			continue
		}
		out.objs = append(out.objs, o)
	}
	if upsert != nil {
		out.objs = append(out.objs, upsert)
	}
	out.g = graph.New(out.objs)
	return out
}

// duplicateNames reports objects of a kind that share a name (DM-INV-04),
// e.g. two creates of one name merged from different commits (docs/07
// IT-API-56).
func (t *tree) duplicateNames() []errs.FieldError {
	seen := map[core.ObjectRef]string{}
	var out []errs.FieldError
	for _, o := range t.objs {
		ref := core.ObjectRef{Kind: o.GetKind(), Name: o.GetName()}
		if id, dup := seen[ref]; dup && id != o.GetID() {
			out = append(out, errs.FieldError{Path: string(ref.Kind) + "/" + ref.Name, Code: CodeDuplicateName,
				Message: fmt.Sprintf("two %s objects are named %q", ref.Kind, ref.Name)})
		}
		seen[ref] = o.GetID()
	}
	return out
}

// Commit implements objectstore.Snapshot.
func (t *tree) Commit() core.CommitSHA { return t.commit }

// Get implements objectstore.Snapshot.
func (t *tree) Get(ref core.ObjectRef) (core.Object, bool) {
	o, ok := t.entryObject(ref)
	return o, ok
}

func (t *tree) entryObject(ref core.ObjectRef) (*object, bool) {
	v, ok := t.g.Get(ref)
	if !ok {
		return nil, false
	}
	so, _ := t.g.Stored(ref)
	r, ok := so.(*storage.Record)
	if !ok {
		r = &storage.Record{Kind: so.GetKind(), ID: so.GetID(), Name: so.GetName(),
			SchemaVersion: so.GetSchemaVersion(), Annotations: so.GetAnnotations(), Spec: so.SpecAny()}
	}
	return &object{Record: r, view: v}, true
}

// List implements objectstore.Snapshot.
func (t *tree) List(kind core.Kind) []objectstore.Entry {
	var out []objectstore.Entry
	for _, v := range t.g.List(kind) {
		o, _ := t.entryObject(v.Ref())
		out = append(out, objectstore.Entry{Object: o, Meta: t.meta[v.Ref()]})
	}
	return out
}

// Referrers implements objectstore.Snapshot.
func (t *tree) Referrers(target core.ObjectRef) []core.ObjectRef { return t.g.Referrers(target) }

// RuntimeAgentOwner implements objectstore.Snapshot.
func (t *tree) RuntimeAgentOwner(name string) (string, string, bool) {
	return t.g.RuntimeAgentOwner(name)
}

// IDOf implements objectstore.Snapshot.
func (t *tree) IDOf(kind core.Kind, name string) (string, bool) { return t.g.IDOf(kind, name) }

// NameOf implements objectstore.Snapshot.
func (t *tree) NameOf(kind core.Kind, id string) (string, bool) { return t.g.NameOf(kind, id) }

// Subscribers implements objectstore.Snapshot.
func (t *tree) Subscribers(endpoint string) []string { return t.g.Subscribers(endpoint) }

// Flags implements objectstore.Snapshot.
func (t *tree) Flags(ref core.ObjectRef) (core.Flags, bool) { return t.g.Flags(ref) }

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
		walkRefs(spec, rp.path, "spec", func(m map[string]any, _ string) {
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
