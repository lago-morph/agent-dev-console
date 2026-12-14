package store_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"testing"

	"sigs.k8s.io/yaml"

	"github.com/lago-morph/agent-dev-console/pkg/contracttest"
	"github.com/lago-morph/agent-dev-console/pkg/contracttest/githttp"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
	"github.com/lago-morph/agent-dev-console/pkg/objectstore"
	"github.com/lago-morph/agent-dev-console/pkg/objectstore/gitops"
	"github.com/lago-morph/agent-dev-console/pkg/objectstore/store"
	"github.com/lago-morph/agent-dev-console/pkg/storage"
)

// testObject stands in for the v1alpha1 view (C1, adc-5fz.8): it implements
// core.Object and storage.Object. Relations store ids; the view resolves
// them to names.
type testObject struct {
	Kind        core.Kind  `json:"kind"`
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Permissions core.Flags `json:"permissions"`
	Text        string     `json:"text,omitempty"`
	ModelIDs    []string   `json:"models,omitempty"`
	EndpointIDs []string   `json:"endpoints,omitempty"`

	modelNames, endpointNames []string
}

func (o *testObject) Ref() core.ObjectRef               { return core.ObjectRef{Kind: o.Kind, Name: o.Name} }
func (o *testObject) Flags() core.Flags                 { return o.Permissions }
func (o *testObject) GetKind() core.Kind                { return o.Kind }
func (o *testObject) GetID() string                     { return o.ID }
func (o *testObject) GetName() string                   { return o.Name }
func (o *testObject) GetSchemaVersion() string          { return "v1alpha1" }
func (o *testObject) GetAnnotations() map[string]string { return nil }
func (o *testObject) SpecAny() any                      { return o }

func (o *testObject) Associations() []core.Association {
	var out []core.Association
	for _, m := range o.modelNames {
		out = append(out, core.Association{Source: o.Ref(), Target: core.ObjectRef{Kind: core.KindModel, Name: m}, Role: "model", AS: "AS-3"})
	}
	for _, e := range o.endpointNames {
		out = append(out, core.Association{Source: o.Ref(), Target: core.ObjectRef{Kind: core.KindEndpoint, Name: e}, Role: "endpoint", AS: "AS-11"})
	}
	return out
}

func (o *testObject) DeepCopyObject() core.Object {
	c := *o
	c.ModelIDs = append([]string(nil), o.ModelIDs...)
	c.EndpointIDs = append([]string(nil), o.EndpointIDs...)
	c.modelNames = append([]string(nil), o.modelNames...)
	c.endpointNames = append([]string(nil), o.endpointNames...)
	return &c
}

// testCodec writes one YAML document per object.
type testCodec struct{}

func (testCodec) Path(kind core.Kind, id string) string {
	return "console/" + strings.ToLower(string(kind)) + "s/" + id + ".yaml"
}

func (testCodec) Encode(obj storage.Object) ([]byte, error) { return yaml.Marshal(obj.(*testObject)) }

func (testCodec) Decode(manifest []byte) (storage.Object, error) {
	var o testObject
	if err := yaml.UnmarshalStrict(manifest, &o); err != nil || o.Kind == "" || o.ID == "" {
		return nil, &errs.ValidationError{Fields: []errs.FieldError{{Code: errs.CodeEnvelopeInvalid, Message: fmt.Sprint(err)}}}
	}
	return &o, nil
}

func (testCodec) SupportedSchemaVersions(core.Kind) []string { return []string{"v1alpha1"} }

func view(so storage.Object, names store.NameLookup) (core.Object, error) {
	o := so.(*testObject).DeepCopyObject().(*testObject)
	o.modelNames, o.endpointNames = nil, nil
	for _, id := range o.ModelIDs {
		if n, ok := names(core.KindModel, id); ok {
			o.modelNames = append(o.modelNames, n)
		}
	}
	for _, id := range o.EndpointIDs {
		if n, ok := names(core.KindEndpoint, id); ok {
			o.endpointNames = append(o.endpointNames, n)
		}
	}
	return o, nil
}

func newID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// build returns the object of kind and name in s with fresh content, keeping
// its id, or a new object.
func build(s objectstore.Snapshot, kind core.Kind, name string) *testObject {
	id, ok := s.IDOf(kind, name)
	if !ok {
		id = newID()
	}
	return &testObject{Kind: kind, ID: id, Name: name}
}

func ids(s objectstore.Snapshot, kind core.Kind, names []string) (out []string) {
	for _, n := range names {
		id, _ := s.IDOf(kind, n)
		out = append(out, id)
	}
	return out
}

type fixture struct {
	srv   *githttp.Server
	store *store.Store
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	srv := githttp.New(t)
	srv.Commit("seed", map[string][]byte{"console/README.md": []byte("managed by the console\n")})
	w, err := gitops.New(gitops.Config{
		URL: srv.URL(), Branch: githttp.Branch, Path: "console", Dir: t.TempDir(),
		Author: gitops.Identity{Name: "bot", Email: "bot@noreply.invalid"}, Depth: 50,
	})
	if err != nil {
		t.Fatal(err)
	}
	s, err := store.New(store.Config{Writer: w, Codec: testCodec{}, View: view})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	return fixture{srv: srv, store: s}
}

func TestObjectStoreContract(t *testing.T) {
	contracttest.ObjectStore(t, func(t *testing.T) contracttest.ObjectStoreHarness {
		f := newFixture(t)
		return contracttest.ObjectStoreHarness{
			Store: f.store,
			Prompt: func(s objectstore.Snapshot, name, text string) core.Object {
				o := build(s, core.KindPrompt, name)
				o.Text = text
				return o
			},
			Model:    func(s objectstore.Snapshot, name string) core.Object { return build(s, core.KindModel, name) },
			Endpoint: func(s objectstore.Snapshot, name string) core.Object { return build(s, core.KindEndpoint, name) },
			Worker: func(s objectstore.Snapshot, name string, models, endpoints []string) core.Object {
				o := build(s, core.KindWorker, name)
				o.ModelIDs, o.EndpointIDs = ids(s, core.KindModel, models), ids(s, core.KindEndpoint, endpoints)
				o.modelNames, o.endpointNames = models, endpoints
				return o
			},
		}
	})
}

var alice = core.Principal{Subject: "sub-alice", Role: core.RoleAdmin}

func head(t *testing.T, s *store.Store) objectstore.Snapshot {
	t.Helper()
	snap, err := s.Head(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

func prompt(name, text string) func(objectstore.Snapshot) (objectstore.ChangeSet, error) {
	return func(s objectstore.Snapshot) (objectstore.ChangeSet, error) {
		o := build(s, core.KindPrompt, name)
		o.Text = text
		return objectstore.ChangeSet{Upserts: []core.Object{o}}, nil
	}
}

func manifest(ns, kind, name, body string) core.Manifest {
	return core.Manifest{APIVersion: "v1", Kind: kind, Namespace: ns, Name: name, Body: []byte(body)}
}

// IT-OS-05 / IT-GIT-01: one change commit with exactly the codec's file at
// the codec's path; the commit message of docs/05 §8.3.
func TestMutateCommitsTheCodecFile(t *testing.T) {
	f := newFixture(t)
	base := head(t, f.store).Commit()
	res, err := f.store.Mutate(context.Background(), objectstore.Mutation{
		Actor: alice, Verb: "create", Primary: core.ObjectRef{Kind: core.KindPrompt, Name: "x"}, BaseCommit: base,
		Build: prompt("x", "hello\n"), Summary: "new prompt",
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.MergeCommit != res.ChangeCommit {
		t.Errorf("a save from the head is a fast-forward: %+v", res)
	}
	id, _ := head(t, f.store).IDOf(core.KindPrompt, "x")
	want := "A\tconsole/prompts/" + id + ".yaml"
	if got := strings.TrimSpace(f.srv.Git("diff-tree", "--no-commit-id", "--name-status", "-r", string(res.ChangeCommit))); got != want {
		t.Errorf("change commit files = %q, want %q", got, want)
	}
	o, _ := head(t, f.store).Get(core.ObjectRef{Kind: core.KindPrompt, Name: "x"})
	enc, _ := testCodec{}.Encode(o.(storage.Object))
	if got := f.srv.Git("show", string(res.ChangeCommit)+":console/prompts/"+id+".yaml"); got != string(enc) {
		t.Errorf("file = %q, want Encode = %q", got, enc)
	}
	body := f.srv.Git("log", "-1", "--format=%B", string(res.ChangeCommit))
	for _, line := range []string{"create prompt/x by sub-alice\n", "\nnew prompt\n", "Console-Actor: sub-alice\n", "Console-Action: create\n", "Console-Change-Id: "} {
		if !strings.Contains(body, line) {
			t.Errorf("message lacks %q:\n%s", line, body)
		}
	}
}

// Generated is the complete set: the change commit writes it and deletes
// generated files it does not hold (docs/04 §3.6).
func TestMutateGeneratedIsTheCompleteSet(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	save := func(gen ...core.Manifest) objectstore.CommitResult {
		t.Helper()
		res, err := f.store.Mutate(ctx, objectstore.Mutation{
			Actor: alice, Verb: "update", Primary: core.ObjectRef{Kind: core.KindPrompt, Name: "p"}, BaseCommit: head(t, f.store).Commit(),
			Build: func(s objectstore.Snapshot) (objectstore.ChangeSet, error) {
				cs, _ := prompt("p", "t\n")(s)
				cs.Generated = gen
				return cs, nil
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	save(manifest("rt", "Agent", "a", "a1\n"), manifest("", "ClusterThing", "c", "c\n"))
	if got := f.srv.Git("show", githttp.Branch+":console/generated/rt/agent/a.yaml"); got != "a1\n" {
		t.Errorf("generated agent = %q", got)
	}
	if got := f.srv.Git("show", githttp.Branch+":console/generated/_cluster/clusterthing/c.yaml"); got != "c\n" {
		t.Errorf("cluster-scoped manifest = %q", got)
	}
	res := save(manifest("rt", "Agent", "b", "b\n"))
	files := strings.Fields(f.srv.Git("ls-tree", "-r", "--name-only", githttp.Branch, "console/generated/"))
	if strings.Join(files, " ") != "console/generated/rt/agent/b.yaml" {
		t.Errorf("generated files = %v, want only b", files)
	}
	if got := strings.Join(strings.Fields(f.srv.Git("diff-tree", "--no-commit-id", "--name-only", "-r", string(res.ChangeCommit))), " "); got !=
		"console/generated/_cluster/clusterthing/c.yaml console/generated/rt/agent/a.yaml console/generated/rt/agent/b.yaml" {
		t.Errorf("change commit touches %s", got)
	}
}

// Concurrent saves both regenerate the same generated file: the conflict
// there is resolved by the set Revalidate computes on the merged tree.
func TestMutateGeneratedConflictResolvedByRevalidate(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	loaded := head(t, f.store).Commit()
	mut := func(name string, revalidate func(objectstore.Snapshot) ([]core.Manifest, error)) (objectstore.CommitResult, error) {
		return f.store.Mutate(ctx, objectstore.Mutation{
			Actor: alice, Verb: "create", Primary: core.ObjectRef{Kind: core.KindPrompt, Name: name}, BaseCommit: loaded,
			Build: func(s objectstore.Snapshot) (objectstore.ChangeSet, error) {
				cs, _ := prompt(name, "t\n")(s)
				cs.Generated = []core.Manifest{manifest("ns", "Table", "routes", "routes: ["+name+"]\n")}
				return cs, nil
			},
			Revalidate: revalidate,
		})
	}
	if _, err := mut("a", nil); err != nil {
		t.Fatal(err)
	}
	// Without Revalidate the conflict in the generated file stands.
	_, err := mut("b", nil)
	var c *errs.MergeConflictError
	if !errors.As(err, &c) || strings.Join(c.Conflicts, ",") != "console/generated/ns/table/routes.yaml" {
		t.Fatalf("err = %v, want a conflict on the routing table", err)
	}
	res, err := mut("b", func(s objectstore.Snapshot) ([]core.Manifest, error) {
		var names []string
		for _, e := range s.List(core.KindPrompt) {
			names = append(names, e.Object.Ref().Name)
		}
		return []core.Manifest{manifest("ns", "Table", "routes", "routes: ["+strings.Join(names, ",")+"]\n")}, nil
	})
	if err != nil {
		t.Fatalf("with Revalidate: %v", err)
	}
	if got := f.srv.Git("show", string(res.MergeCommit)+":console/generated/ns/table/routes.yaml"); got != "routes: [a,b]\n" {
		t.Errorf("routing table = %q", got)
	}
}

// IT-OS-09 (r7): a foreign commit between fetch and push is merged; Build
// runs once, Revalidate again on the tree with the foreign commit.
func TestMutateRetriesRejectedPush(t *testing.T) {
	f := newFixture(t)
	loaded := head(t, f.store).Commit()
	f.srv.BeforeNextPush(func() {
		f.srv.Commit("foreign", map[string][]byte{"console/prompts/foreign.yaml": []byte("kind: Prompt\nid: f00\nname: foreign\npermissions: {adminEdit: false, adminConnect: false}\n")})
	})
	builds := 0
	var saw []bool
	res, err := f.store.Mutate(context.Background(), objectstore.Mutation{
		Actor: alice, Verb: "create", Primary: core.ObjectRef{Kind: core.KindPrompt, Name: "mine"}, BaseCommit: loaded,
		Build: func(s objectstore.Snapshot) (objectstore.ChangeSet, error) {
			builds++
			return prompt("mine", "m\n")(s)
		},
		Revalidate: func(s objectstore.Snapshot) ([]core.Manifest, error) {
			_, ok := s.Get(core.ObjectRef{Kind: core.KindPrompt, Name: "foreign"})
			saw = append(saw, ok)
			return nil, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if builds != 1 || len(saw) != 2 || saw[0] || !saw[1] {
		t.Errorf("Build ran %d times; Revalidate saw the foreign object %v; want 1 and [false true]", builds, saw)
	}
	now := head(t, f.store)
	if now.Commit() != res.MergeCommit {
		t.Errorf("head %s, want %s", now.Commit(), res.MergeCommit)
	}
	for _, n := range []string{"mine", "foreign"} {
		if _, ok := now.Get(core.ObjectRef{Kind: core.KindPrompt, Name: n}); !ok {
			t.Errorf("%s missing from the head", n)
		}
	}
}

// IT-OS-11 (r7): a permission re-check on the merged tree that fails is
// returned as is; nothing is pushed.
func TestMutateRevalidateForbiddenIsNotPushed(t *testing.T) {
	f := newFixture(t)
	before := head(t, f.store).Commit()
	_, err := f.store.Mutate(context.Background(), objectstore.Mutation{
		Actor: alice, Verb: "create", Primary: core.ObjectRef{Kind: core.KindPrompt, Name: "x"}, BaseCommit: before,
		Build:      prompt("x", "x\n"),
		Revalidate: func(objectstore.Snapshot) ([]core.Manifest, error) { return nil, &errs.ForbiddenError{} },
	})
	var fe *errs.ForbiddenError
	if !errors.As(err, &fe) {
		t.Fatalf("err = %v, want *errs.ForbiddenError", err)
	}
	if f.srv.Head() != string(before) {
		t.Error("pushed although Revalidate failed")
	}
}

func TestMutateDeleteOfUnknownObject(t *testing.T) {
	f := newFixture(t)
	_, err := f.store.Mutate(context.Background(), objectstore.Mutation{
		Actor: alice, Verb: "delete", Primary: core.ObjectRef{Kind: core.KindPrompt, Name: "nope"}, BaseCommit: head(t, f.store).Commit(),
		Build: func(objectstore.Snapshot) (objectstore.ChangeSet, error) {
			return objectstore.ChangeSet{Deletes: []core.ObjectRef{{Kind: core.KindPrompt, Name: "nope"}}}, nil
		},
	})
	var nf *errs.NotFoundError
	if !errors.As(err, &nf) {
		t.Errorf("err = %v, want *errs.NotFoundError", err)
	}
}

// An out-of-band file the codec cannot decode is listed with its error;
// the other objects are unaffected (docs/04 §3.4 failure modes).
func TestSnapshotUndecodableFile(t *testing.T) {
	f := newFixture(t)
	if _, err := f.store.Mutate(context.Background(), objectstore.Mutation{
		Actor: alice, Verb: "create", Primary: core.ObjectRef{Kind: core.KindPrompt, Name: "ok"}, BaseCommit: head(t, f.store).Commit(),
		Build: prompt("ok", "fine\n"),
	}); err != nil {
		t.Fatal(err)
	}
	f.srv.Commit("out of band", map[string][]byte{"console/prompts/broken.yaml": []byte("not: [valid\n")})
	s, err := f.store.At(context.Background(), core.CommitSHA(f.srv.Head()))
	if err != nil {
		t.Fatal(err)
	}
	list := s.List(core.KindPrompt)
	if len(list) != 2 || list[0].Object == nil || list[0].Object.Ref().Name != "ok" || list[1].Object != nil {
		t.Fatalf("List = %+v", list)
	}
	var v *errs.ValidationError
	if !errors.As(list[1].Error, &v) || v.Fields[0].Code != errs.CodeEnvelopeInvalid {
		t.Errorf("Error = %v, want EnvelopeInvalid", list[1].Error)
	}
	if list[1].Meta.LastCommit != core.CommitSHA(f.srv.Head()) || list[1].Meta.UpdatedBy != "" {
		t.Errorf("Meta = %+v, want the out-of-band commit without actor", list[1].Meta)
	}
}

// GitMeta.LastCommit is the change commit, not the merge commit (R0 20e).
func TestGitMetaLastCommitIsTheChangeCommit(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	loaded := head(t, f.store).Commit()
	if _, err := f.store.Mutate(ctx, objectstore.Mutation{Actor: alice, Verb: "create", BaseCommit: loaded, Build: prompt("a", "a\n")}); err != nil {
		t.Fatal(err)
	}
	bob := core.Principal{Subject: "sub-bob"}
	res, err := f.store.Mutate(ctx, objectstore.Mutation{Actor: bob, Verb: "create", BaseCommit: loaded, Build: prompt("b", "b\n")})
	if err != nil {
		t.Fatal(err)
	}
	if res.MergeCommit == res.ChangeCommit {
		t.Fatal("expected a merge commit")
	}
	for _, e := range head(t, f.store).List(core.KindPrompt) {
		if e.Object.Ref().Name == "b" && (e.Meta.LastCommit != res.ChangeCommit || e.Meta.CreatedBy != "sub-bob" || e.Meta.UpdatedAt.IsZero()) {
			t.Errorf("Meta of b = %+v, want LastCommit %s by sub-bob", e.Meta, res.ChangeCommit)
		}
	}
}
