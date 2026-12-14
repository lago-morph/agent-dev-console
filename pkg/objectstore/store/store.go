// Package store is the ObjectStore of the console (docs/04 §3.4, §4.2.3):
// snapshots of the console objects in the GitOps repo at a commit, read with
// the ObjectCodec, and writes as change commits on a branch from the commit a
// page was loaded at, merged into gitops.branch (docs/00 §19.5 A-31).
package store

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"
	"sync"
	"time"

	"go.opentelemetry.io/otel/trace"

	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
	"github.com/lago-morph/agent-dev-console/pkg/objectstore"
	"github.com/lago-morph/agent-dev-console/pkg/objectstore/gitops"
	"github.com/lago-morph/agent-dev-console/pkg/storage"
)

// NameLookup returns the console name of the object of a kind with a stable
// id (DM-INV-43).
type NameLookup func(kind core.Kind, id string) (name string, ok bool)

// View turns a decoded storage object into the kind-agnostic core.Object:
// Ref, Flags and Associations, with the ids its relations store resolved to
// names through names. The result must also implement storage.Object, so
// that a Build can return it (changed) for the store to encode. The v1alpha1
// view is the object model's (C1, bead adc-5fz.8).
type View func(o storage.Object, names NameLookup) (core.Object, error)

// Config configures a Store.
type Config struct {
	Writer *gitops.Writer
	Codec  storage.ObjectCodec
	View   View
	// FetchInterval is gitops.fetchInterval (default 30 s): Head fetches
	// when the last fetch is older.
	FetchInterval time.Duration
	// Now is the clock; nil means time.Now.
	Now func() time.Time
}

// kinds are the seven console kinds, whose directories come from the codec.
var kinds = []core.Kind{
	core.KindWorker, core.KindModel, core.KindConnection, core.KindGitRepository,
	core.KindPrompt, core.KindCredential, core.KindEndpoint,
}

// cacheSize is the number of snapshots kept besides the head: the commits
// that open pages were loaded at.
const cacheSize = 32

// Store implements objectstore.ObjectStore.
type Store struct {
	cfg       Config
	w         *gitops.Writer
	kindOfDir map[string]core.Kind
	genDir    string // <path>/generated/

	mu        sync.Mutex
	head      core.CommitSHA
	lastFetch time.Time
	cache     map[core.CommitSHA]*snapshot
	order     []core.CommitSHA // cache keys, oldest first
}

var _ objectstore.ObjectStore = (*Store)(nil)

// New returns a Store; Start must be called before any other method.
func New(cfg Config) (*Store, error) {
	if cfg.Writer == nil || cfg.Codec == nil || cfg.View == nil {
		return nil, errors.New("store: Writer, Codec and View are required")
	}
	if cfg.FetchInterval <= 0 {
		cfg.FetchInterval = 30 * time.Second
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	s := &Store{
		cfg: cfg, w: cfg.Writer, kindOfDir: map[string]core.Kind{},
		genDir: cfg.Writer.Path() + "/generated/",
		cache:  map[core.CommitSHA]*snapshot{},
	}
	for _, k := range kinds {
		s.kindOfDir[path.Dir(cfg.Codec.Path(k, "id"))] = k
	}
	return s, nil
}

// Start makes the initial clone and reads the head. Errors:
// *errs.UnavailableError{git}, *errs.TimeoutError.
func (s *Store) Start(ctx context.Context) error {
	head, err := s.w.Open(ctx)
	if err != nil {
		return err
	}
	s.setHead(head)
	return nil
}

func (s *Store) setHead(head core.CommitSHA) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.head, s.lastFetch = head, s.cfg.Now()
}

// Head implements objectstore.ObjectStore. It fetches when the last fetch is
// older than FetchInterval (docs/04 §3.4: periodic fetch, and after own
// commits).
func (s *Store) Head(ctx context.Context) (objectstore.Snapshot, error) {
	s.mu.Lock()
	head, stale := s.head, s.cfg.Now().Sub(s.lastFetch) >= s.cfg.FetchInterval
	s.mu.Unlock()
	if stale {
		var err error
		if head, err = s.w.Fetch(ctx); err != nil {
			return nil, err
		}
		s.setHead(head)
	}
	return s.snapshot(ctx, head)
}

// At implements objectstore.ObjectStore; a commit missing from the clone is
// fetched once.
func (s *Store) At(ctx context.Context, commit core.CommitSHA) (objectstore.Snapshot, error) {
	ok, err := s.known(ctx, commit)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, &errs.NotFoundError{}
	}
	return s.snapshot(ctx, commit)
}

// known reports whether the commit is in the clone, fetching once if not.
func (s *Store) known(ctx context.Context, commit core.CommitSHA) (bool, error) {
	if commit == "" {
		return false, nil
	}
	s.mu.Lock()
	_, cached := s.cache[commit]
	s.mu.Unlock()
	if cached {
		return true, nil
	}
	if ok, err := s.w.HasCommit(ctx, commit); err != nil || ok {
		return ok, err
	}
	head, err := s.w.Fetch(ctx)
	if err != nil {
		return false, err
	}
	s.setHead(head)
	return s.w.HasCommit(ctx, commit)
}

// snapshot returns the cached snapshot of a commit in the clone, or reads it.
func (s *Store) snapshot(ctx context.Context, commit core.CommitSHA) (*snapshot, error) {
	s.mu.Lock()
	snap, ok := s.cache[commit]
	s.mu.Unlock()
	if ok {
		return snap, nil
	}
	snap, err := s.read(ctx, commit)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.cache[commit]; !ok {
		s.cache[commit] = snap
		s.order = append(s.order, commit)
		for len(s.order) > cacheSize {
			oldest := s.order[0]
			s.order = s.order[1:]
			if oldest == s.head {
				s.order = append(s.order, oldest) // keep the head
				continue
			}
			delete(s.cache, oldest)
		}
	}
	return snap, nil
}

// read decodes the tree of a commit ("" is the empty repository).
func (s *Store) read(ctx context.Context, commit core.CommitSHA) (*snapshot, error) {
	snap := &snapshot{
		commit: commit, objects: map[core.ObjectRef]core.Object{}, lists: map[core.Kind][]objectstore.Entry{},
		ids: map[core.Kind]map[string]string{}, names: map[core.Kind]map[string]string{}, generated: map[string][]byte{},
	}
	if commit == "" {
		snap.index()
		return snap, nil
	}
	tree, err := s.w.ReadTree(ctx, commit)
	if err != nil {
		return nil, err
	}
	history, err := s.w.History(ctx, commit)
	if err != nil {
		return nil, err
	}
	type decoded struct {
		path string
		kind core.Kind
		obj  storage.Object
		err  error
	}
	var files []decoded
	for p, data := range tree {
		if strings.HasPrefix(p, s.genDir) {
			snap.generated[p] = data
			continue
		}
		kind, ok := s.kindOfDir[path.Dir(p)]
		if !ok || path.Ext(p) != ".yaml" {
			continue // README.md, .gitkeep, files the console does not own
		}
		obj, err := s.cfg.Codec.Decode(data)
		if err == nil && obj.GetKind() != kind {
			err = &errs.ValidationError{Fields: []errs.FieldError{{
				Path: p, Code: errs.CodeEnvelopeInvalid, Message: fmt.Sprintf("a %s in the directory of %s", obj.GetKind(), kind),
			}}}
		}
		if err != nil {
			files = append(files, decoded{path: p, kind: kind, err: err})
			continue
		}
		if snap.ids[kind] == nil {
			snap.ids[kind], snap.names[kind] = map[string]string{}, map[string]string{}
		}
		snap.ids[kind][obj.GetName()] = obj.GetID()
		snap.names[kind][obj.GetID()] = obj.GetName()
		files = append(files, decoded{path: p, kind: kind, obj: obj})
	}
	names := func(kind core.Kind, id string) (string, bool) {
		n, ok := snap.names[kind][id]
		return n, ok
	}
	var broken []decoded
	for _, f := range files {
		meta := gitMeta(history[f.path])
		if f.err != nil {
			broken = append(broken, f)
			continue
		}
		o, err := s.cfg.View(f.obj, names)
		if err != nil {
			f.err = err
			broken = append(broken, f)
			continue
		}
		snap.objects[o.Ref()] = o
		snap.lists[f.kind] = append(snap.lists[f.kind], objectstore.Entry{Object: o, Meta: meta})
	}
	for kind, list := range snap.lists {
		sort.Slice(list, func(i, j int) bool { return list[i].Object.Ref().Name < list[j].Object.Ref().Name })
		snap.lists[kind] = list
	}
	// Undecodable files (out-of-band edits) follow the objects, by path.
	sort.Slice(broken, func(i, j int) bool { return broken[i].path < broken[j].path })
	for _, f := range broken {
		snap.lists[f.kind] = append(snap.lists[f.kind], objectstore.Entry{Meta: gitMeta(history[f.path]), Error: f.err})
	}
	snap.index()
	return snap, nil
}

func gitMeta(h gitops.FileHistory) objectstore.GitMeta {
	return objectstore.GitMeta{
		CreatedBy: h.Created.Actor, CreatedAt: h.Created.Time,
		UpdatedBy: h.Updated.Actor, UpdatedAt: h.Updated.Time,
		LastCommit: h.Updated.Commit,
	}
}

// Mutate implements objectstore.ObjectStore (docs/04 §4.2.3, §6.2; the order
// of Build and Revalidate is the provisional R0 decision 20a, bead adc-mee).
func (s *Store) Mutate(ctx context.Context, m objectstore.Mutation) (objectstore.CommitResult, error) {
	ok, err := s.known(ctx, m.BaseCommit)
	if err != nil {
		return objectstore.CommitResult{}, err
	}
	if !ok {
		return objectstore.CommitResult{}, &errs.ValidationError{Fields: []errs.FieldError{{
			Path: "baseCommit", Code: errs.CodeUnknownCommit, Message: "commit " + string(m.BaseCommit) + " is not known",
		}}}
	}
	base, err := s.snapshot(ctx, m.BaseCommit)
	if err != nil {
		return objectstore.CommitResult{}, err
	}
	cs, err := m.Build(base)
	if err != nil {
		return objectstore.CommitResult{}, err
	}
	files, err := s.changeFiles(base, cs)
	if err != nil {
		return objectstore.CommitResult{}, err
	}
	change, err := s.w.CommitOnBranch(ctx, m.BaseCommit, objectstore.Commit{
		Writes: files.Writes, Deletes: files.Deletes,
		Message: objectstore.CommitMessage{
			Verb: m.Verb, Kind: string(m.Primary.Kind), Name: m.Primary.Name, ActorSubject: m.Actor.Subject,
			Summary: m.Summary, TraceID: traceID(ctx), ChangeID: newChangeID(s.cfg.Now()), Action: m.Verb,
		},
	})
	if err != nil {
		return objectstore.CommitResult{}, err
	}
	defer func() { _ = s.w.DropBranch(context.WithoutCancel(ctx), change) }()

	for {
		target, err := s.w.Fetch(ctx)
		if err != nil {
			return objectstore.CommitResult{}, err
		}
		mr, err := s.w.Merge(ctx, target, change)
		if err != nil {
			return objectstore.CommitResult{}, err
		}
		if len(mr.Conflicts) > 0 && (m.Revalidate == nil || !s.allGenerated(mr.Conflicts)) {
			return objectstore.CommitResult{}, gitops.ConflictError(mr)
		}
		if m.Revalidate != nil {
			if mr, err = s.revalidate(ctx, m, mr); err != nil {
				return objectstore.CommitResult{}, err
			}
		}
		err = s.w.Push(ctx, mr)
		if errors.Is(err, gitops.ErrPushRejected) {
			continue // the branch moved: fetch, merge and revalidate again
		}
		if err != nil {
			return objectstore.CommitResult{}, err
		}
		s.setHead(mr.Commit)
		return objectstore.CommitResult{ChangeCommit: change, MergeCommit: mr.Commit}, nil
	}
}

// revalidate runs m.Revalidate on the merged tree and replaces the generated
// manifests of the merge with its set (D-Q-47). Conflicts in generated files
// are resolved this way too: the set replaces them.
func (s *Store) revalidate(ctx context.Context, m objectstore.Mutation, mr gitops.MergeResult) (gitops.MergeResult, error) {
	merged, err := s.snapshot(ctx, mr.Commit)
	if err != nil {
		return mr, err
	}
	gen, err := m.Revalidate(merged)
	if err != nil {
		var v *errs.ValidationError
		if errors.As(err, &v) {
			out := &errs.ValidationError{
				Fields:       append([]errs.FieldError{{Path: "", Code: errs.CodeMergeValidationFailed, Message: "the merged tree fails validation"}}, v.Fields...),
				ChangeCommit: mr.Change, TargetCommit: mr.Target,
			}
			return mr, out
		}
		return mr, err
	}
	files, err := s.generatedFiles(merged.generated, gen)
	if err != nil {
		return mr, err
	}
	return s.w.Amend(ctx, mr, files)
}

func (s *Store) allGenerated(paths []string) bool {
	for _, p := range paths {
		if !strings.HasPrefix(p, s.genDir) {
			return false
		}
	}
	return true
}

// changeFiles turns a ChangeSet into the files of the change commit, against
// the tree of base.
func (s *Store) changeFiles(base *snapshot, cs objectstore.ChangeSet) (gitops.Files, error) {
	files := gitops.Files{Writes: map[string][]byte{}}
	for _, o := range cs.Upserts {
		so, ok := o.(storage.Object)
		if !ok {
			return files, fmt.Errorf("store: upsert %v does not implement storage.Object", o.Ref())
		}
		if so.GetKind() != o.Ref().Kind || so.GetID() == "" {
			return files, fmt.Errorf("store: upsert %v has kind %q and id %q", o.Ref(), so.GetKind(), so.GetID())
		}
		data, err := s.cfg.Codec.Encode(so)
		if err != nil {
			return files, err
		}
		files.Writes[s.cfg.Codec.Path(so.GetKind(), so.GetID())] = data
	}
	for _, ref := range cs.Deletes {
		id, ok := base.IDOf(ref.Kind, ref.Name)
		if !ok {
			return files, &errs.NotFoundError{Ref: ref}
		}
		files.Deletes = append(files.Deletes, s.cfg.Codec.Path(ref.Kind, id))
	}
	gen, err := s.generatedFiles(base.generated, cs.Generated)
	if err != nil {
		return files, err
	}
	for p, data := range gen.Writes {
		files.Writes[p] = data
	}
	files.Deletes = append(files.Deletes, gen.Deletes...)
	return files, nil
}

// generatedFiles returns the changes that make the generated files of a tree
// (have) equal to the complete set want (docs/04 §3.6, docs/00 §19.5).
func (s *Store) generatedFiles(have map[string][]byte, want []core.Manifest) (gitops.Files, error) {
	files := gitops.Files{Writes: map[string][]byte{}}
	keep := map[string]bool{}
	for _, m := range want {
		p, err := s.generatedPath(m)
		if err != nil {
			return files, err
		}
		if keep[p] {
			return files, fmt.Errorf("store: two generated manifests at %s", p)
		}
		keep[p] = true
		if old, ok := have[p]; !ok || string(old) != string(m.Body) {
			files.Writes[p] = m.Body
		}
	}
	for p := range have {
		if !keep[p] {
			files.Deletes = append(files.Deletes, p)
		}
	}
	sort.Strings(files.Deletes)
	return files, nil
}

// generatedPath is <path>/generated/<namespace>/<kind-lowercase>/<name>.yaml
// (docs/05 §8.1; docs/04 §3.6, D-Q-44). A cluster-scoped manifest (no
// namespace) goes to the directory _cluster (provisional, adc-8b9.md).
func (s *Store) generatedPath(m core.Manifest) (string, error) {
	ns := m.Namespace
	if ns == "" {
		ns = "_cluster"
	}
	for _, part := range []string{ns, m.Kind, m.Name} {
		if part == "" || strings.ContainsAny(part, "/\\\x00\n") || part == "." || part == ".." {
			return "", fmt.Errorf("store: generated manifest %s/%s %q: invalid path part %q", m.Namespace, m.Kind, m.Name, part)
		}
	}
	return s.genDir + ns + "/" + strings.ToLower(m.Kind) + "/" + m.Name + ".yaml", nil
}

func traceID(ctx context.Context) string {
	if sc := trace.SpanContextFromContext(ctx); sc.HasTraceID() {
		return sc.TraceID().String()
	}
	return ""
}

// newChangeID returns a UUIDv7 (RFC 9562) for Console-Change-Id (docs/05
// §8.3).
func newChangeID(now time.Time) string {
	var b [16]byte
	_, _ = rand.Read(b[6:])
	ms := uint64(now.UnixMilli())
	binary.BigEndian.PutUint16(b[0:2], uint16(ms>>32))
	binary.BigEndian.PutUint32(b[2:6], uint32(ms))
	b[6] = 0x70 | b[6]&0x0f
	b[8] = 0x80 | b[8]&0x3f
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
