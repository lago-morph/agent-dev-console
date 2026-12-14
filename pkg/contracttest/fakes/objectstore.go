package fakes

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
	"github.com/lago-morph/agent-dev-console/pkg/objectstore"
	"github.com/lago-morph/agent-dev-console/pkg/runtime"
)

// ObjectStore is an in-memory objectstore.ObjectStore: a history of commits,
// each with the tree of console objects. A Mutate builds against the tree at
// BaseCommit and merges into the head (A-31).
//
// Do not test merge behaviour against this fake. It deviates from the real
// store in two ways:
//
//   - The merge works per object, not per line. A mutation conflicts whenever
//     an object it writes or deletes was also changed between BaseCommit and
//     the head. Git merges two changes to different lines of one file (docs/07
//     IT-OS-25 variant, IT-GIT-10); the fake reports a conflict.
//   - Nothing is validated on the merged tree. Build is called once, with the
//     snapshot at BaseCommit. Two creates of the same name from one base both
//     succeed and leave two objects of that name; the real pipeline answers
//     422 mergeValidationFailed (D-Q-47, docs/07 IT-API-56).
//
// ChangeSet.Generated is the complete desired set of generated manifests
// (docs/04 §3.6); the fake keeps it per change commit and writes no files.
type ObjectStore struct {
	mu        sync.Mutex
	now       func() time.Time
	seq       int
	head      core.CommitSHA
	trees     map[core.CommitSHA]tree
	generated map[core.CommitSHA][]runtime.Manifest
}

type objectKey struct {
	kind core.Kind
	id   string
}

// stored is one object in a tree. Trees share *stored values: an object is
// unchanged between two commits iff both trees hold the same pointer.
type stored struct {
	id   string
	obj  core.Object
	meta objectstore.GitMeta
}

type tree map[objectKey]*stored

var _ objectstore.ObjectStore = (*ObjectStore)(nil)

// NewObjectStore returns a started store whose head is an empty tree.
func NewObjectStore() *ObjectStore {
	s := &ObjectStore{
		now:       time.Now,
		trees:     map[core.CommitSHA]tree{},
		generated: map[core.CommitSHA][]runtime.Manifest{},
	}
	s.head = s.newCommit(tree{})
	return s
}

func (s *ObjectStore) newCommit(t tree) core.CommitSHA {
	s.seq++
	sum := sha1.Sum(fmt.Appendf(nil, "fakes.ObjectStore commit %d", s.seq))
	sha := core.CommitSHA(hex.EncodeToString(sum[:]))
	s.trees[sha] = t
	return sha
}

// Head implements objectstore.ObjectStore.
func (s *ObjectStore) Head(context.Context) (objectstore.Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return &snapshot{commit: s.head, tree: s.trees[s.head]}, nil
}

// At implements objectstore.ObjectStore.
func (s *ObjectStore) At(_ context.Context, commit core.CommitSHA) (objectstore.Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.trees[commit]
	if !ok {
		return nil, &errs.NotFoundError{}
	}
	return &snapshot{commit: commit, tree: t}, nil
}

// Mutate implements objectstore.ObjectStore.
func (s *ObjectStore) Mutate(_ context.Context, m objectstore.Mutation) (objectstore.CommitResult, error) {
	s.mu.Lock()
	base, ok := s.trees[m.BaseCommit]
	s.mu.Unlock()
	if !ok {
		return objectstore.CommitResult{}, &errs.ValidationError{Fields: []errs.FieldError{
			{Path: "baseCommit", Code: errs.CodeUnknownCommit, Message: "unknown commit"},
		}}
	}
	cs, err := m.Build(&snapshot{commit: m.BaseCommit, tree: base})
	if err != nil {
		return objectstore.CommitResult{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	changed := tree{}
	touched := map[objectKey]bool{}
	for k, v := range base {
		changed[k] = v
	}
	// The change commit's SHA is needed for GitMeta.LastCommit before the
	// tree is complete; the tree is filled in below.
	change := s.newCommit(changed)
	for _, ref := range cs.Deletes {
		for k, v := range base {
			if v.obj.Ref() == ref {
				delete(changed, k)
				touched[k] = true
			}
		}
	}
	for _, o := range cs.Upserts {
		id := ""
		if withID, ok := o.(interface{ GetID() string }); ok {
			id = withID.GetID()
		}
		if id == "" {
			for k, v := range base {
				if k.kind == o.Ref().Kind && v.obj.Ref() == o.Ref() {
					id = k.id
				}
			}
		}
		if id == "" {
			s.seq++
			id = fmt.Sprintf("00000000-0000-4000-8000-%012d", s.seq)
		}
		k := objectKey{kind: o.Ref().Kind, id: id}
		meta := objectstore.GitMeta{
			CreatedBy: m.Actor.Subject, CreatedAt: now,
			UpdatedBy: m.Actor.Subject, UpdatedAt: now,
			LastCommit: change,
		}
		if old, ok := base[k]; ok {
			meta.CreatedBy, meta.CreatedAt = old.meta.CreatedBy, old.meta.CreatedAt
		}
		changed[k] = &stored{id: id, obj: o.DeepCopyObject(), meta: meta}
		touched[k] = true
	}
	s.generated[change] = append([]runtime.Manifest(nil), cs.Generated...)

	if s.head == m.BaseCommit {
		// Fast-forward: the merged tree is the change commit's tree.
		if err := s.revalidate(m, change, s.head, change, changed); err != nil {
			return objectstore.CommitResult{}, err
		}
		s.head = change
		return objectstore.CommitResult{ChangeCommit: change, MergeCommit: change}, nil
	}
	target := s.trees[s.head]
	merged := tree{}
	for k, v := range target {
		merged[k] = v
	}
	var conflicts []string
	for k := range touched {
		if base[k] != target[k] {
			conflicts = append(conflicts, string(k.kind)+"/"+k.id)
			continue
		}
		if v, ok := changed[k]; ok {
			merged[k] = v
		} else {
			delete(merged, k)
		}
	}
	if len(conflicts) > 0 {
		sort.Strings(conflicts)
		return objectstore.CommitResult{}, &errs.MergeConflictError{
			Conflicts: conflicts, ChangeCommit: change, TargetCommit: s.head,
		}
	}
	mergeCommit := s.newCommit(merged)
	if err := s.revalidate(m, change, s.head, mergeCommit, merged); err != nil {
		return objectstore.CommitResult{}, err
	}
	s.head = mergeCommit
	return objectstore.CommitResult{ChangeCommit: change, MergeCommit: s.head}, nil
}

// revalidate runs m.Revalidate on the merged tree (D-Q-47). On success the
// returned set is the generated set of the merge result; on failure the
// error is a *errs.ValidationError with field code mergeValidationFailed
// naming the change and target commits, and the head does not move.
func (s *ObjectStore) revalidate(m objectstore.Mutation, change, target, result core.CommitSHA, merged tree) error {
	if m.Revalidate == nil {
		s.generated[result] = s.generated[change]
		return nil
	}
	gen, err := m.Revalidate(&snapshot{commit: result, tree: merged})
	if err != nil {
		fields := []errs.FieldError{{Code: errs.CodeMergeValidationFailed,
			Message: fmt.Sprintf("validation of the merge of %s into %s failed", change, target)}}
		var ve *errs.ValidationError
		if errors.As(err, &ve) {
			fields = append(fields, ve.Fields...)
		} else {
			return err
		}
		return &errs.ValidationError{Fields: fields, ChangeCommit: change, TargetCommit: target}
	}
	s.generated[result] = append([]runtime.Manifest(nil), gen...)
	return nil
}

// Generated returns, for a change commit, the ChangeSet.Generated of the
// mutation that produced it, and for a merge result (MergeCommit) the set
// Mutation.Revalidate returned on the merged tree (or Build's set when
// Revalidate is nil): the complete set of generated manifests (docs/04 §3.6;
// a manifest absent from it is one the real store deletes). The Snapshot
// interface gives no access to generated manifests; tests use this.
func (s *ObjectStore) Generated(commit core.CommitSHA) []runtime.Manifest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]runtime.Manifest(nil), s.generated[commit]...)
}

// snapshot is the immutable view of one tree. Trees are never changed after
// their commit was made, and objects are copied on the way out.
type snapshot struct {
	commit core.CommitSHA
	tree   tree
}

func (s *snapshot) Commit() core.CommitSHA { return s.commit }

// sorted returns the objects of the tree ordered by (kind, name, id).
func (s *snapshot) sorted() []*stored {
	out := make([]*stored, 0, len(s.tree))
	for _, v := range s.tree {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i].obj.Ref(), out[j].obj.Ref()
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		return out[i].id < out[j].id
	})
	return out
}

func (s *snapshot) find(ref core.ObjectRef) *stored {
	for _, v := range s.sorted() {
		if v.obj.Ref() == ref {
			return v
		}
	}
	return nil
}

func (s *snapshot) Get(ref core.ObjectRef) (core.Object, bool) {
	v := s.find(ref)
	if v == nil {
		return nil, false
	}
	return v.obj.DeepCopyObject(), true
}

func (s *snapshot) List(kind core.Kind) []objectstore.Entry {
	var out []objectstore.Entry
	for _, v := range s.sorted() {
		if v.obj.Ref().Kind == kind {
			out = append(out, objectstore.Entry{Object: v.obj.DeepCopyObject(), Meta: v.meta})
		}
	}
	return out
}

func (s *snapshot) Referrers(target core.ObjectRef) []core.ObjectRef {
	var out []core.ObjectRef
	for _, v := range s.sorted() {
		for _, a := range v.obj.Associations() {
			if a.Target == target {
				out = append(out, v.obj.Ref())
				break
			}
		}
	}
	return out
}

func (s *snapshot) RuntimeAgentOwner(runtimeAgentName string) (worker, model string, ok bool) {
	for _, v := range s.sorted() {
		if v.obj.Ref().Kind != core.KindWorker {
			continue
		}
		for _, a := range v.obj.Associations() {
			if a.Target.Kind == core.KindModel && v.obj.Ref().Name+"-"+a.Target.Name == runtimeAgentName {
				return v.obj.Ref().Name, a.Target.Name, true
			}
		}
	}
	return "", "", false
}

func (s *snapshot) IDOf(kind core.Kind, name string) (string, bool) {
	v := s.find(core.ObjectRef{Kind: kind, Name: name})
	if v == nil {
		return "", false
	}
	return v.id, true
}

func (s *snapshot) NameOf(kind core.Kind, id string) (string, bool) {
	v, ok := s.tree[objectKey{kind: kind, id: id}]
	if !ok {
		return "", false
	}
	return v.obj.Ref().Name, true
}

func (s *snapshot) Subscribers(endpoint string) []string {
	var out []string
	for _, ref := range s.Referrers(core.ObjectRef{Kind: core.KindEndpoint, Name: endpoint}) {
		if ref.Kind == core.KindWorker {
			out = append(out, ref.Name)
		}
	}
	return out
}

func (s *snapshot) Flags(ref core.ObjectRef) (core.Flags, bool) {
	v := s.find(ref)
	if v == nil {
		return core.Flags{}, false
	}
	return v.obj.Flags(), true
}
