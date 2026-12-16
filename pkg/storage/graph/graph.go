// Package graph indexes the console objects of one tree (one commit of the
// GitOps repo): the kind-agnostic core.Object view with its associations
// resolved from ids to names, the name <-> id index (DM-INV-43), the
// relationship index behind the delete rule (DM-INV-44, docs/00 §20.3), the
// Runtime Agent index (FR-072) and Endpoint subscribers (docs/04 §3.4). It is
// pure and immutable after New; the ObjectStore's Snapshot builds on it.
package graph

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sort"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
	"github.com/lago-morph/agent-dev-console/pkg/storage"
)

// Roles of the associations (docs/05 §1.3; core.Association.Role).
const (
	RoleModel                = "model"                    // AS-3
	RoleConnection           = "connection"               // AS-4
	RoleGitRepository        = "gitRepository"            // AS-5
	RoleEndpoint             = "endpoint"                 // AS-11
	RoleCredentialInference  = "credential.inference"     // AS-6
	RoleCredentialConnection = "credential.connection"    // AS-7 (legacy; per origin: OriginCredentialRole)
	RoleCredentialGitRepo    = "credential.gitRepository" // AS-9
	RoleCredentialEndpoint   = "credential.endpoint"      // AS-12
)

// OriginCredentialRole is the role of the credential of the Connection
// origin named origin (AS-7, docs/00 §31). Its role class (the role without
// the bracketed suffix, as for ChainRole) is RoleCredentialConnection, so
// the PolicyEngine matches a locked origin credential by credential and
// in/name/format, not by origin: renaming the origin or moving the
// identical block to another origin keeps the lock; removing it does not
// (decision log adc-2l2.1 item 4).
func OriginCredentialRole(origin string) string {
	return fmt.Sprintf("%s[%s]", RoleCredentialConnection, origin)
}

// ChainRole is the role of the i-th system-prompt chain item (AS-1, AS-2).
func ChainRole(i int) string { return fmt.Sprintf("promptChain[%d]", i) }

type key struct {
	kind core.Kind
	s    string
}

// Graph is the index of one tree.
type Graph struct {
	byName    map[key]*object // (kind, name)
	byID      map[key]*object // (kind, id)
	referrers map[core.ObjectRef][]core.ObjectRef
	agents    map[string][2]string // runtime agent id -> worker, model
	subs      map[string][]string  // endpoint name -> worker names
	kinds     map[core.Kind][]*object
}

// New indexes the objects of one tree. Each SpecAny must be a pointer to the
// v1alpha1 spec of its kind (as storage.Record from a codec). Objects are
// indexed in (kind, name, id) order; if two objects of a kind share a name,
// the first one owns the name (the tree is then invalid, DM-INV-04, which
// cross-object validation reports). A reference to an id that does not
// exist is kept with an empty target name and indexes nothing.
func New(objs []storage.Object) *Graph {
	sorted := append([]storage.Object(nil), objs...)
	sort.SliceStable(sorted, func(i, j int) bool {
		a, b := sorted[i], sorted[j]
		if a.GetKind() != b.GetKind() {
			return a.GetKind() < b.GetKind()
		}
		if a.GetName() != b.GetName() {
			return a.GetName() < b.GetName()
		}
		return a.GetID() < b.GetID()
	})
	g := &Graph{
		byName: map[key]*object{}, byID: map[key]*object{},
		referrers: map[core.ObjectRef][]core.ObjectRef{},
		agents:    map[string][2]string{}, subs: map[string][]string{},
		kinds: map[core.Kind][]*object{},
	}
	for _, o := range sorted {
		obj := &object{Object: o, ref: core.ObjectRef{Kind: o.GetKind(), Name: o.GetName()}}
		if _, dup := g.byName[key{o.GetKind(), o.GetName()}]; !dup {
			g.byName[key{o.GetKind(), o.GetName()}] = obj
			g.kinds[o.GetKind()] = append(g.kinds[o.GetKind()], obj)
		}
		if _, dup := g.byID[key{o.GetKind(), o.GetID()}]; !dup {
			g.byID[key{o.GetKind(), o.GetID()}] = obj
		}
	}
	for _, kind := range storage.Kinds {
		for _, obj := range g.kinds[kind] {
			var err error
			obj.flags, obj.assocs, err = describe(obj.ref, obj.SpecAny(), g.NameOf)
			if err != nil {
				panic(err.Error())
			}
			g.indexRelations(obj)
		}
	}
	for t, rs := range g.referrers {
		g.referrers[t] = sortRefs(rs)
	}
	return g
}

// name resolves an id of a kind to the current name ("" if unknown).
func (g *Graph) name(kind core.Kind, id string) string {
	if o, ok := g.byID[key{kind, id}]; ok {
		return o.ref.Name
	}
	return ""
}

func (g *Graph) indexRelations(obj *object) {
	seen := map[core.ObjectRef]bool{}
	for _, a := range obj.assocs {
		if a.Target.Name == "" || seen[a.Target] {
			continue
		}
		seen[a.Target] = true
		g.referrers[a.Target] = append(g.referrers[a.Target], obj.ref)
	}
	if obj.ref.Kind != core.KindWorker {
		return
	}
	for _, a := range obj.assocs {
		switch {
		case a.Role == RoleModel && a.Target.Name != "":
			id := obj.ref.Name + "-" + a.Target.Name
			if _, dup := g.agents[id]; !dup {
				g.agents[id] = [2]string{obj.ref.Name, a.Target.Name}
			}
		case a.Role == RoleEndpoint && a.Target.Name != "":
			if s := g.subs[a.Target.Name]; len(s) == 0 || s[len(s)-1] != obj.ref.Name {
				g.subs[a.Target.Name] = append(s, obj.ref.Name)
			}
		}
	}
}

// Get returns the core.Object view of an object.
func (g *Graph) Get(ref core.ObjectRef) (core.Object, bool) {
	o, ok := g.byName[key{ref.Kind, ref.Name}]
	if !ok {
		return nil, false
	}
	return o, true
}

// Stored returns the storage object (kind, id, name, spec) of ref.
func (g *Graph) Stored(ref core.ObjectRef) (storage.Object, bool) {
	o, ok := g.byName[key{ref.Kind, ref.Name}]
	if !ok {
		return nil, false
	}
	return o.Object, true
}

// List returns the objects of a kind sorted by name.
func (g *Graph) List(kind core.Kind) []core.Object {
	out := make([]core.Object, len(g.kinds[kind]))
	for i, o := range g.kinds[kind] {
		out[i] = o
	}
	return out
}

// IDOf maps a name to the stable id (DM-INV-43).
func (g *Graph) IDOf(kind core.Kind, name string) (string, bool) {
	o, ok := g.byName[key{kind, name}]
	if !ok {
		return "", false
	}
	return o.GetID(), true
}

// NameOf maps a stable id to the current name (DM-INV-43).
func (g *Graph) NameOf(kind core.Kind, id string) (string, bool) {
	n := g.name(kind, id)
	return n, n != ""
}

// Flags returns the object's permission flags (authz.TargetFlags shape).
func (g *Graph) Flags(ref core.ObjectRef) (core.Flags, bool) {
	o, ok := g.byName[key{ref.Kind, ref.Name}]
	if !ok {
		return core.Flags{}, false
	}
	return o.flags, true
}

// Contains returns the objects ref holds a relation to (it is the
// container), sorted by kind and name. Inline text and secretRef slots are
// not relations.
func (g *Graph) Contains(ref core.ObjectRef) []core.ObjectRef {
	o, ok := g.byName[key{ref.Kind, ref.Name}]
	if !ok {
		return nil
	}
	var out []core.ObjectRef
	seen := map[core.ObjectRef]bool{}
	for _, a := range o.assocs {
		if a.Target.Name != "" && !seen[a.Target] {
			seen[a.Target] = true
			out = append(out, a.Target)
		}
	}
	return sortRefs(out)
}

// Referrers returns the objects holding a relation to ref, sorted by kind
// and name.
func (g *Graph) Referrers(ref core.ObjectRef) []core.ObjectRef {
	return append([]core.ObjectRef(nil), g.referrers[ref]...)
}

// InUse returns the *errs.InUseError for deleting ref while it holds or is
// held by any relation (DM-INV-44, docs/00 §20.3), or nil if it may be
// deleted as far as relations go.
func (g *Graph) InUse(ref core.ObjectRef) error {
	c, r := g.Contains(ref), g.Referrers(ref)
	if len(c) == 0 && len(r) == 0 {
		return nil
	}
	return &errs.InUseError{Contains: c, Referrers: r}
}

// RuntimeAgentOwner returns the Worker and Model of a Runtime Agent id
// <worker>-<model>. If two pairs give the same id (DM-INV-05 violated) the
// first Worker in name order owns it.
func (g *Graph) RuntimeAgentOwner(id string) (worker, model string, ok bool) {
	p, ok := g.agents[id]
	return p[0], p[1], ok
}

// Subscribers returns the Workers whose endpointRefs contain the Endpoint,
// sorted by name.
func (g *Graph) Subscribers(endpoint string) []string {
	return append([]string(nil), g.subs[endpoint]...)
}

func sortRefs(rs []core.ObjectRef) []core.ObjectRef {
	sort.Slice(rs, func(i, j int) bool {
		if rs[i].Kind != rs[j].Kind {
			return rs[i].Kind < rs[j].Kind
		}
		return rs[i].Name < rs[j].Name
	})
	return rs
}

// View returns the core.Object view of one stored object (docs/04 §4.1):
// Ref, Flags (spec.permissions) and Associations AS-1..AS-12 in the
// canonical order of Graph.Get, with the ids its relations store resolved to
// console names through names (DM-INV-43). An id names does not know gives
// an association with an empty target name (cross-object validation reports
// it, DM-INV-06). The result also implements storage.Object (the object it
// was built from), so that a Mutation.Build can return it for the codec to
// encode. SpecAny of o must be a pointer to the v1alpha1 spec of its kind.
func View(o storage.Object, names func(kind core.Kind, id string) (string, bool)) (core.Object, error) {
	if o == nil {
		return nil, errors.New("graph: nil object")
	}
	ref := core.ObjectRef{Kind: o.GetKind(), Name: o.GetName()}
	flags, assocs, err := describe(ref, o.SpecAny(), names)
	if err != nil {
		return nil, err
	}
	return &object{Object: o, ref: ref, flags: flags, assocs: assocs}, nil
}

// describe computes the flags and associations of an object; names resolves
// a relation's id to the target's name.
func describe(ref core.ObjectRef, spec any, names func(kind core.Kind, id string) (string, bool)) (core.Flags, []core.Association, error) {
	var p v1alpha1.Permissions
	var as []core.Association
	add := func(a core.Association) {
		a.Source = ref
		as = append(as, a)
	}
	target := func(kind core.Kind, id string) core.ObjectRef {
		n, _ := names(kind, id)
		return core.ObjectRef{Kind: kind, Name: n}
	}
	refs := func(kind core.Kind, role, as string, list []v1alpha1.WorkerRef) {
		var group []core.Association
		for _, r := range list {
			group = append(group, core.Association{Target: target(kind, r.ID), Role: role, AS: as, AdminRelate: isTrue(r.AdminRelate)})
		}
		sort.SliceStable(group, func(i, j int) bool { return group[i].Target.Name < group[j].Target.Name })
		for _, a := range group {
			add(a)
		}
	}
	// slot adds the credential slot of a container: a relation for
	// credentialRef, an association with zero target for secretRef.
	slot := func(role, as string, cr *v1alpha1.LocalObjectRef, sr *v1alpha1.SecretKeyRef, locked *bool, attrs map[string]string) {
		switch {
		case cr != nil:
			add(core.Association{Target: target(core.KindCredential, cr.ID), Role: role, AS: as, Attrs: attrs, AdminRelate: isTrue(locked)})
		case sr != nil:
			if attrs == nil {
				attrs = map[string]string{}
			}
			attrs["secretRef"] = sr.Name + "/" + sr.Key
			add(core.Association{Role: role, AS: as, Attrs: attrs, AdminRelate: isTrue(locked)})
		}
	}
	if want := storage.NewSpec(ref.Kind); want == nil || reflect.TypeOf(want) != reflect.TypeOf(spec) {
		return core.Flags{}, nil, fmt.Errorf("graph: %s %q has spec type %T", ref.Kind, ref.Name, spec)
	}
	switch s := spec.(type) {
	case *v1alpha1.WorkerSpec:
		p = s.Permissions
		for i, item := range s.SystemPrompt {
			if item.PromptRef != nil {
				add(core.Association{Target: target(core.KindPrompt, item.PromptRef.ID), Role: ChainRole(i), AS: "AS-1", AdminRelate: isTrue(item.AdminRelate)})
			} else if item.Text != nil {
				add(core.Association{Role: ChainRole(i), AS: "AS-2", Attrs: map[string]string{"text": *item.Text}, AdminRelate: isTrue(item.AdminRelate)})
			}
		}
		refs(core.KindModel, RoleModel, "AS-3", s.ModelRefs)
		refs(core.KindConnection, RoleConnection, "AS-4", s.ConnectionRefs)
		refs(core.KindGitRepository, RoleGitRepository, "AS-5", s.GitRepositoryRefs)
		refs(core.KindEndpoint, RoleEndpoint, "AS-11", s.EndpointRefs)
	case *v1alpha1.ModelSpec:
		p = s.Permissions
		slot(RoleCredentialInference, "AS-6", s.CredentialRef, s.SecretRef, s.CredentialAdminRelate, nil)
	case *v1alpha1.ConnectionSpec:
		p = s.Permissions
		if b := s.Credential; b != nil {
			slot(RoleCredentialConnection, "AS-7", b.CredentialRef, b.SecretRef, b.AdminRelate,
				map[string]string{"in": b.In, "name": b.Name, "format": b.Format})
		}
		for _, o := range s.Egress.Origins {
			if b := o.Credential; b != nil {
				slot(OriginCredentialRole(o.Name), "AS-7", b.CredentialRef, b.SecretRef, b.AdminRelate,
					map[string]string{"in": b.In, "name": b.Name, "format": b.Format})
			}
		}
	case *v1alpha1.GitRepositorySpec:
		p = s.Permissions
		if a := s.Auth; a != nil {
			slot(RoleCredentialGitRepo, "AS-9", a.CredentialRef, a.SecretRef, a.AdminRelate,
				map[string]string{"scheme": a.Scheme, "username": a.Username, "headerName": a.HeaderName, "format": a.Format})
		}
	case *v1alpha1.EndpointSpec:
		p = s.Permissions
		slot(RoleCredentialEndpoint, "AS-12", s.CredentialRef, s.SecretRef, s.CredentialAdminRelate, nil)
	case *v1alpha1.PromptSpec:
		p = s.Permissions
	case *v1alpha1.CredentialSpec:
		p = s.Permissions
	}
	return core.Flags{AdminEdit: isTrue(p.AdminEdit), AdminConnect: isTrue(p.AdminConnect)}, as, nil
}

func isTrue(b *bool) bool { return b != nil && *b }

// object is the core.Object view of one stored object; it is also that
// storage.Object.
type object struct {
	storage.Object
	ref    core.ObjectRef
	flags  core.Flags
	assocs []core.Association
}

func (o *object) Ref() core.ObjectRef { return o.ref }
func (o *object) Flags() core.Flags   { return o.flags }

// Stored returns the storage object behind the view.
func (o *object) Stored() storage.Object { return o.Object }

func (o *object) Associations() []core.Association {
	out := make([]core.Association, len(o.assocs))
	for i, a := range o.assocs {
		out[i] = copyAssoc(a)
	}
	return out
}

// DeepCopyObject copies the view and the stored object behind it (as a
// storage.Record; the spec through its JSON form).
func (o *object) DeepCopyObject() core.Object {
	c := *o
	c.assocs = o.Associations()
	c.Object = copyStored(o.Object)
	return &c
}

func copyStored(s storage.Object) storage.Object {
	spec := storage.NewSpec(s.GetKind())
	b, err := json.Marshal(s.SpecAny())
	if err == nil {
		err = json.Unmarshal(b, spec)
	}
	if err != nil {
		// Unreachable for the v1alpha1 specs View accepts.
		panic(fmt.Sprintf("graph: copy %s %q: %v", s.GetKind(), s.GetName(), err))
	}
	var ann map[string]string
	if a := s.GetAnnotations(); a != nil {
		ann = make(map[string]string, len(a))
		for k, v := range a {
			ann[k] = v
		}
	}
	return &storage.Record{
		Kind: s.GetKind(), ID: s.GetID(), Name: s.GetName(), SchemaVersion: s.GetSchemaVersion(),
		Annotations: ann, Spec: spec,
	}
}

var (
	_ core.Object    = (*object)(nil)
	_ storage.Object = (*object)(nil)
)

func copyAssoc(a core.Association) core.Association {
	if a.Attrs != nil {
		m := make(map[string]string, len(a.Attrs))
		for k, v := range a.Attrs {
			m[k] = v
		}
		a.Attrs = m
	}
	return a
}
