package validate

import (
	"fmt"
	"sort"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
	"github.com/lago-morph/agent-dev-console/pkg/storage"
)

// Field codes of the cross-object rules. The docs name no code for them
// (pkg/core/errs); these are provisional (adc-5fz.6, decision log
// docs/owner-review/2026-12-14-orch/adc-5fz.md). DM-INV-14 and DM-INV-34 use
// errs.CodeCredentialTypeMismatch.
const (
	CodeNameTaken             = "NameTaken"             // DM-INV-04
	CodeReferenceNotFound     = "ReferenceNotFound"     // DM-INV-06, DM-INV-38
	CodeRuntimeAgentIDInvalid = "RuntimeAgentIdInvalid" // DM-INV-02
	CodeRuntimeAgentIDTaken   = "RuntimeAgentIdTaken"   // DM-INV-05
)

// Tree checks the cross-object rules of docs/05 §7 on one tree (the objects
// of one commit, after the change): DM-INV-02, -04, -05, -06 (with -38 for
// endpointRefs), -14 and -34. A rename is checked like a create name
// (DM-INV-43) because the rules read the current names. The per-object rules
// are Object's; permission rules are the PolicyEngine's.
//
// With changed empty, every violation in the tree is reported. Otherwise
// only violations that involve a changed object (by its name after the
// change): one on the object itself, or a Runtime Agent id whose Worker or
// Model is changed (a Model rename can break a Worker's id).
//
// Each violation is reported on the object holding the field. Its path is
// the field path (metadata.name, spec.modelRefs[0].id, ...) for changed[0]
// (the primary object of the save) and "<Kind>/<name>.<field path>" for any
// other object.
//
// The result is nil or *errs.ValidationError.
func Tree(objs []storage.Object, changed ...core.ObjectRef) error {
	t := newTree(objs)
	var out []errs.FieldError
	for _, f := range t.check() {
		if len(changed) > 0 && !involves(f.involves, changed) {
			continue
		}
		fe := f.fe
		if len(changed) == 0 || f.on != changed[0] {
			fe.Path = string(f.on.Kind) + "/" + f.on.Name + "." + fe.Path
		}
		out = append(out, fe)
	}
	if len(out) == 0 {
		return nil
	}
	return &errs.ValidationError{Fields: out}
}

func involves(refs, changed []core.ObjectRef) bool {
	for _, r := range refs {
		for _, c := range changed {
			if r == c {
				return true
			}
		}
	}
	return false
}

type idKey struct {
	kind core.Kind
	id   string
}

type tree struct {
	objs []storage.Object // in kind order, then name, then id
	byID map[idKey]storage.Object
}

type finding struct {
	on       core.ObjectRef
	involves []core.ObjectRef
	fe       errs.FieldError
}

func refOf(o storage.Object) core.ObjectRef {
	return core.ObjectRef{Kind: o.GetKind(), Name: o.GetName()}
}

func kindIndex(k core.Kind) int {
	for i, x := range storage.Kinds {
		if x == k {
			return i
		}
	}
	return len(storage.Kinds)
}

func newTree(objs []storage.Object) *tree {
	sorted := append([]storage.Object(nil), objs...)
	sort.SliceStable(sorted, func(i, j int) bool {
		a, b := sorted[i], sorted[j]
		if ka, kb := kindIndex(a.GetKind()), kindIndex(b.GetKind()); ka != kb {
			return ka < kb
		}
		if a.GetName() != b.GetName() {
			return a.GetName() < b.GetName()
		}
		return a.GetID() < b.GetID()
	})
	t := &tree{objs: sorted, byID: map[idKey]storage.Object{}}
	for _, o := range sorted {
		if _, dup := t.byID[idKey{o.GetKind(), o.GetID()}]; !dup {
			t.byID[idKey{o.GetKind(), o.GetID()}] = o
		}
	}
	return t
}

func (t *tree) check() []finding {
	var fs []finding
	fs = append(fs, t.uniqueNames()...)
	fs = append(fs, t.references()...)
	fs = append(fs, t.runtimeAgentIDs()...)
	return fs
}

func onSelf(o storage.Object, path, code, format string, args ...any) finding {
	r := refOf(o)
	return finding{on: r, involves: []core.ObjectRef{r}, fe: errs.FieldError{Path: path, Code: code, Message: fmt.Sprintf(format, args...)}}
}

// nameGroup is the namespace of names: per kind, with Connection and
// GitRepository sharing one (DM-INV-04).
func nameGroup(k core.Kind) core.Kind {
	if k == core.KindGitRepository {
		return core.KindConnection
	}
	return k
}

// uniqueNames: DM-INV-04.
func (t *tree) uniqueNames() []finding {
	groups := map[idKey][]storage.Object{}
	for _, o := range t.objs {
		k := idKey{nameGroup(o.GetKind()), o.GetName()}
		groups[k] = append(groups[k], o)
	}
	var fs []finding
	for _, o := range t.objs {
		for _, other := range groups[idKey{nameGroup(o.GetKind()), o.GetName()}] {
			if other == o {
				continue
			}
			fs = append(fs, onSelf(o, "metadata.name", CodeNameTaken,
				"name %q is already used by %s %s (DM-INV-04)", o.GetName(), other.GetKind(), other.GetID()))
			break
		}
	}
	return fs
}

// ref is one relation stored on an object: the field path of its id, the
// target kind and id.
type ref struct {
	path string
	kind core.Kind
	id   string
}

func refsOf(o storage.Object) []ref {
	var rs []ref
	add := func(path string, kind core.Kind, r *v1alpha1.LocalObjectRef) {
		if r != nil {
			rs = append(rs, ref{path + ".id", kind, r.ID})
		}
	}
	list := func(field string, kind core.Kind, l []v1alpha1.WorkerRef) {
		for i := range l {
			add(fmt.Sprintf("spec.%s[%d]", field, i), kind, &l[i].LocalObjectRef)
		}
	}
	switch s := o.SpecAny().(type) {
	case *v1alpha1.WorkerSpec:
		for i, item := range s.SystemPrompt {
			add(fmt.Sprintf("spec.systemPrompt[%d].promptRef", i), core.KindPrompt, item.PromptRef)
		}
		list("modelRefs", core.KindModel, s.ModelRefs)
		list("connectionRefs", core.KindConnection, s.ConnectionRefs)
		list("gitRepositoryRefs", core.KindGitRepository, s.GitRepositoryRefs)
		list("endpointRefs", core.KindEndpoint, s.EndpointRefs)
	case *v1alpha1.ModelSpec:
		add("spec.credentialRef", core.KindCredential, s.CredentialRef)
	case *v1alpha1.EndpointSpec:
		add("spec.credentialRef", core.KindCredential, s.CredentialRef)
	case *v1alpha1.ConnectionSpec:
		if s.Credential != nil {
			add("spec.credential.credentialRef", core.KindCredential, s.Credential.CredentialRef)
		}
		for i, eo := range s.Egress.Origins {
			if eo.Credential != nil {
				add(fmt.Sprintf("spec.egress.origins[%d].credential.credentialRef", i), core.KindCredential, eo.Credential.CredentialRef)
			}
		}
	case *v1alpha1.GitRepositorySpec:
		if s.Auth != nil {
			add("spec.auth.credentialRef", core.KindCredential, s.Auth.CredentialRef)
		}
	}
	return rs
}

// references: DM-INV-06 (and DM-INV-38 for endpointRefs), DM-INV-14,
// DM-INV-34. A secretRef is not checked (docs/00 §19.2).
func (t *tree) references() []finding {
	var fs []finding
	for _, o := range t.objs {
		for _, r := range refsOf(o) {
			target, ok := t.byID[idKey{r.kind, r.id}]
			if !ok {
				msg := fmt.Sprintf("no %s with id %q", r.kind, r.id)
				for _, k := range storage.Kinds {
					if other, ok := t.byID[idKey{k, r.id}]; ok {
						msg += fmt.Sprintf(" (it is %s %s)", k, other.GetName())
					}
				}
				fs = append(fs, onSelf(o, r.path, CodeReferenceNotFound, "%s (DM-INV-06)", msg))
				continue
			}
			if r.kind != core.KindCredential {
				continue
			}
			cs, ok := target.SpecAny().(*v1alpha1.CredentialSpec)
			if !ok {
				continue
			}
			if allowed := credentialTypes(o); allowed != nil && !contains(allowed, cs.Type) {
				fs = append(fs, onSelf(o, r.path, errs.CodeCredentialTypeMismatch,
					"Credential %s has type %q; %s needs %s", target.GetName(), cs.Type, credentialRule(o), typeList(allowed)))
			}
		}
	}
	return fs
}

// credentialTypes are the Credential types the object's credentialRef may
// have, or nil for any type (Connection, GitRepository: DM-INV-14, -45).
func credentialTypes(o storage.Object) []v1alpha1.CredentialType {
	switch s := o.SpecAny().(type) {
	case *v1alpha1.ModelSpec:
		return []v1alpha1.CredentialType{v1alpha1.CredentialTypeAPIKey, v1alpha1.CredentialTypeBearerToken}
	case *v1alpha1.EndpointSpec:
		switch s.Type {
		case v1alpha1.EndpointTypeWebhook:
			return []v1alpha1.CredentialType{v1alpha1.CredentialTypeWebhookSharedSecret}
		case v1alpha1.EndpointTypeBearerToken:
			return []v1alpha1.CredentialType{v1alpha1.CredentialTypeBearerToken}
		}
	}
	return nil
}

func credentialRule(o storage.Object) string {
	if s, ok := o.SpecAny().(*v1alpha1.EndpointSpec); ok {
		return fmt.Sprintf("an Endpoint of type %q (DM-INV-34)", s.Type)
	}
	return "a Model (DM-INV-14)"
}

func contains(l []v1alpha1.CredentialType, t v1alpha1.CredentialType) bool {
	for _, x := range l {
		if x == t {
			return true
		}
	}
	return false
}

func typeList(l []v1alpha1.CredentialType) string {
	s := fmt.Sprintf("%q", l[0])
	for _, t := range l[1:] {
		s += fmt.Sprintf(" or %q", t)
	}
	return s
}

// runtimeAgentIDs: DM-INV-02 (each <worker>-<model> is a DNS label) and
// DM-INV-05 (pairwise distinct across the installation).
func (t *tree) runtimeAgentIDs() []finding {
	type pair struct {
		worker, model storage.Object
		path          string
	}
	var pairs []pair
	byID := map[string][]int{}
	for _, o := range t.objs {
		s, ok := o.SpecAny().(*v1alpha1.WorkerSpec)
		if !ok {
			continue
		}
		for i, r := range s.ModelRefs {
			m, ok := t.byID[idKey{core.KindModel, r.ID}]
			if !ok {
				continue
			}
			id := o.GetName() + "-" + m.GetName()
			byID[id] = append(byID[id], len(pairs))
			pairs = append(pairs, pair{o, m, fmt.Sprintf("spec.modelRefs[%d].id", i)})
		}
	}
	var fs []finding
	for _, p := range pairs {
		id := p.worker.GetName() + "-" + p.model.GetName()
		involved := []core.ObjectRef{refOf(p.worker), refOf(p.model)}
		if !ValidName(id) {
			fs = append(fs, finding{on: refOf(p.worker), involves: involved, fe: errs.FieldError{
				Path: p.path, Code: CodeRuntimeAgentIDInvalid,
				Message: fmt.Sprintf("Runtime Agent id %q (Worker %s, Model %s) is not a DNS label of at most 63 characters (DM-INV-02)", id, p.worker.GetName(), p.model.GetName()),
			}})
		}
		for _, j := range byID[id] {
			q := pairs[j]
			if q.worker == p.worker && q.model == p.model {
				continue
			}
			fs = append(fs, finding{on: refOf(p.worker), involves: involved, fe: errs.FieldError{
				Path: p.path, Code: CodeRuntimeAgentIDTaken,
				Message: fmt.Sprintf("Runtime Agent id %q of Model %s is also the id of Worker %s with Model %s (DM-INV-05)", id, p.model.GetName(), q.worker.GetName(), q.model.GetName()),
			}})
			break
		}
	}
	return fs
}
