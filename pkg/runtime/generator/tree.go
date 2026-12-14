package generator

import (
	"fmt"
	"sort"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
	"github.com/lago-morph/agent-dev-console/pkg/objectstore"
)

// SpecObject is what the generator needs of an object of a Snapshot: the
// kind-agnostic view plus the two storage.Object methods (docs/05 §10.1) that
// give the stable id and the v1alpha1 <Kind>Spec. The ObjectStore's
// core.Object values must implement it (provisional decision, bead adc-r6u.3,
// docs/owner-review/2026-12-14-orch/adc-r6u.md).
type SpecObject interface {
	core.Object
	GetID() string
	// SpecAny returns the v1alpha1 <Kind>Spec of the object, as a value or a
	// pointer.
	SpecAny() any
}

// CodeReferenceNotFound is the field error code of a reference by id to an
// object that is not in the tree.
const CodeReferenceNotFound = "ReferenceNotFound"

// Tree is the decoded content of one snapshot: every valid console object as
// its v1alpha1 type, sorted by name. metadata.name is the console name and
// metadata.labels[v1alpha1.LabelID] the stable id (docs/05 §2.0). Objects
// whose Entry.Error is set (invalid out-of-band manifests) are left out: they
// generate nothing (docs/04 §3.6).
type Tree struct {
	Workers         []*v1alpha1.Worker
	Models          []*v1alpha1.Model
	Connections     []*v1alpha1.Connection
	GitRepositories []*v1alpha1.GitRepository
	Prompts         []*v1alpha1.Prompt
	Credentials     []*v1alpha1.Credential
	Endpoints       []*v1alpha1.Endpoint

	names map[core.Kind]map[string]string // kind -> id -> name
}

// Load decodes the objects of a snapshot.
func Load(s objectstore.Snapshot) (*Tree, error) {
	t := &Tree{names: map[core.Kind]map[string]string{}}
	kinds := []core.Kind{core.KindWorker, core.KindModel, core.KindConnection, core.KindGitRepository,
		core.KindPrompt, core.KindCredential, core.KindEndpoint}
	for _, kind := range kinds {
		t.names[kind] = map[string]string{}
		entries := s.List(kind)
		sort.SliceStable(entries, func(i, j int) bool { return name(entries[i]) < name(entries[j]) })
		for _, e := range entries {
			if e.Error != nil || e.Object == nil {
				continue
			}
			o, ok := e.Object.(SpecObject)
			if !ok {
				return nil, fmt.Errorf("generator: %s %q: object of type %T has no GetID/SpecAny", kind, e.Object.Ref().Name, e.Object)
			}
			if err := t.add(kind, o); err != nil {
				return nil, err
			}
		}
	}
	return t, nil
}

func name(e objectstore.Entry) string {
	if e.Object == nil {
		return ""
	}
	return e.Object.Ref().Name
}

func meta(kind core.Kind, o SpecObject) (metav1.TypeMeta, metav1.ObjectMeta) {
	return metav1.TypeMeta{Kind: string(kind)},
		metav1.ObjectMeta{Name: o.Ref().Name, Labels: map[string]string{v1alpha1.LabelID: o.GetID()}}
}

func (t *Tree) add(kind core.Kind, o SpecObject) error {
	tm, om := meta(kind, o)
	spec := o.SpecAny()
	bad := func() error {
		return fmt.Errorf("generator: %s %q: SpecAny returned %T", kind, om.Name, spec)
	}
	switch kind {
	case core.KindWorker:
		s, ok := specOf[v1alpha1.WorkerSpec](spec)
		if !ok {
			return bad()
		}
		t.Workers = append(t.Workers, &v1alpha1.Worker{TypeMeta: tm, ObjectMeta: om, Spec: s})
	case core.KindModel:
		s, ok := specOf[v1alpha1.ModelSpec](spec)
		if !ok {
			return bad()
		}
		t.Models = append(t.Models, &v1alpha1.Model{TypeMeta: tm, ObjectMeta: om, Spec: s})
	case core.KindConnection:
		s, ok := specOf[v1alpha1.ConnectionSpec](spec)
		if !ok {
			return bad()
		}
		t.Connections = append(t.Connections, &v1alpha1.Connection{TypeMeta: tm, ObjectMeta: om, Spec: s})
	case core.KindGitRepository:
		s, ok := specOf[v1alpha1.GitRepositorySpec](spec)
		if !ok {
			return bad()
		}
		t.GitRepositories = append(t.GitRepositories, &v1alpha1.GitRepository{TypeMeta: tm, ObjectMeta: om, Spec: s})
	case core.KindPrompt:
		s, ok := specOf[v1alpha1.PromptSpec](spec)
		if !ok {
			return bad()
		}
		t.Prompts = append(t.Prompts, &v1alpha1.Prompt{TypeMeta: tm, ObjectMeta: om, Spec: s})
	case core.KindCredential:
		s, ok := specOf[v1alpha1.CredentialSpec](spec)
		if !ok {
			return bad()
		}
		t.Credentials = append(t.Credentials, &v1alpha1.Credential{TypeMeta: tm, ObjectMeta: om, Spec: s})
	case core.KindEndpoint:
		s, ok := specOf[v1alpha1.EndpointSpec](spec)
		if !ok {
			return bad()
		}
		t.Endpoints = append(t.Endpoints, &v1alpha1.Endpoint{TypeMeta: tm, ObjectMeta: om, Spec: s})
	}
	t.names[kind][o.GetID()] = om.Name
	return nil
}

func specOf[T any](v any) (T, bool) {
	switch s := v.(type) {
	case T:
		return s, true
	case *T:
		if s != nil {
			return *s, true
		}
	}
	var zero T
	return zero, false
}

// NameOf returns the console name of the object of a kind with a stable id.
func (t *Tree) NameOf(kind core.Kind, id string) (string, bool) {
	n, ok := t.names[kind][id]
	return n, ok
}

// refResolver collects unresolved references while building.
type refResolver struct {
	t    *Tree
	errs []errs.FieldError
}

// name resolves a reference by id; path names the referring field.
func (r *refResolver) name(kind core.Kind, id, path string) (string, bool) {
	n, ok := r.t.NameOf(kind, id)
	if !ok {
		r.errs = append(r.errs, errs.FieldError{Path: path, Code: CodeReferenceNotFound,
			Message: fmt.Sprintf("%s with id %q not found", kind, id)})
	}
	return n, ok
}

func (r *refResolver) err() error {
	if len(r.errs) == 0 {
		return nil
	}
	return &errs.ValidationError{Fields: r.errs}
}

func byName[T interface{ GetName() string }](list []T, n string) (T, bool) {
	i := sort.Search(len(list), func(i int) bool { return list[i].GetName() >= n })
	if i < len(list) && list[i].GetName() == n {
		return list[i], true
	}
	var zero T
	return zero, false
}
