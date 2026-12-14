package contracttest

import (
	"context"
	"sort"
	"testing"

	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
	"github.com/lago-morph/agent-dev-console/pkg/objectstore"
)

// ObjectStoreHarness is one ObjectStore under test with the means to build
// console objects it can commit. The store is started and its GitOps repo
// holds no console objects.
//
// The four constructors return an object of the implementation's own type,
// valid enough to be committed. s is the snapshot the object is built against
// (as in Mutation.Build): if s holds an object of that kind and name, the
// result is that object (same stable id) with the given content; otherwise it
// is a new object. Names of other objects are resolved in s.
type ObjectStoreHarness struct {
	Store objectstore.ObjectStore
	// Prompt returns the Prompt name with the given text.
	Prompt func(s objectstore.Snapshot, name, text string) core.Object
	// Model returns the Model name.
	Model func(s objectstore.Snapshot, name string) core.Object
	// Endpoint returns the Endpoint name.
	Endpoint func(s objectstore.Snapshot, name string) core.Object
	// Worker returns the Worker name that contains the given Models (AS-3)
	// and subscribes to the given Endpoints (AS-11), all present in s.
	Worker func(s objectstore.Snapshot, name string, models, endpoints []string) core.Object
}

// ObjectStore is the contract suite of objectstore.ObjectStore and its
// Snapshot (docs/04 §4.2.3; edit conflicts: docs/00 §19.5 A-31). newHarness
// returns a fresh store for one test.
//
// The order of Build and Revalidate, the error for an unknown BaseCommit and
// the fast-forward case follow the provisional R0 decisions on bead adc-mee
// (docs/owner-review/2026-12-14-orch/adc-mee.md).
//
// Not covered: two concurrent changes to different lines of one object;
// Entry.Error of an out-of-band manifest; *errs.UnavailableError.
func ObjectStore(t *testing.T, newHarness func(t *testing.T) ObjectStoreHarness) {
	ctx := context.Background()
	alice := core.Principal{Subject: "sub-alice", Issuer: "https://idp.test", Role: core.RoleAdmin}
	bob := core.Principal{Subject: "sub-bob", Issuer: "https://idp.test", Role: core.RoleUser}

	head := func(t *testing.T, h ObjectStoreHarness) objectstore.Snapshot {
		t.Helper()
		s, err := h.Store.Head(ctx)
		if err != nil {
			t.Fatalf("Head: %v", err)
		}
		return s
	}
	// change is one mutation that upserts a single object.
	type change struct {
		primary core.ObjectRef
		build   func(s objectstore.Snapshot) core.Object
	}
	mutate := func(h ObjectStoreHarness, actor core.Principal, verb string, base core.CommitSHA, c change) (objectstore.CommitResult, error) {
		return h.Store.Mutate(ctx, objectstore.Mutation{
			Actor: actor, Verb: verb, BaseCommit: base, Primary: c.primary,
			Build: func(s objectstore.Snapshot) (objectstore.ChangeSet, error) {
				return objectstore.ChangeSet{Upserts: []core.Object{c.build(s)}}, nil
			},
		})
	}
	// save is mutate from the current head; it must succeed.
	save := func(t *testing.T, h ObjectStoreHarness, actor core.Principal, verb string, c change) objectstore.CommitResult {
		t.Helper()
		res, err := mutate(h, actor, verb, head(t, h).Commit(), c)
		if err != nil {
			t.Fatalf("Mutate: %v", err)
		}
		return res
	}
	ref := func(kind core.Kind, name string) core.ObjectRef { return core.ObjectRef{Kind: kind, Name: name} }
	prompt := func(h ObjectStoreHarness, name, text string) change {
		return change{ref(core.KindPrompt, name), func(s objectstore.Snapshot) core.Object { return h.Prompt(s, name, text) }}
	}
	promptRef := func(name string) core.ObjectRef { return ref(core.KindPrompt, name) }

	t.Run("HeadAndAt", func(t *testing.T) {
		h := newHarness(t)
		s := head(t, h)
		if s.Commit() == "" {
			t.Fatal("Head().Commit() is empty")
		}
		if again := head(t, h); again.Commit() != s.Commit() {
			t.Errorf("Head moved without a write: %s then %s", s.Commit(), again.Commit())
		}
		at, err := h.Store.At(ctx, s.Commit())
		if err != nil {
			t.Fatalf("At(head): %v", err)
		}
		if at.Commit() != s.Commit() {
			t.Errorf("At(%s).Commit() = %s", s.Commit(), at.Commit())
		}
	})

	t.Run("AtUnknownCommit", func(t *testing.T) {
		h := newHarness(t)
		_, err := h.Store.At(ctx, "0123456789abcdef0123456789abcdef01234567")
		requireErr[*errs.NotFoundError](t, err)
	})

	t.Run("MutateCreate", func(t *testing.T) {
		h := newHarness(t)
		base := head(t, h)
		var built []core.CommitSHA
		res, err := h.Store.Mutate(ctx, objectstore.Mutation{
			Actor: alice, Verb: "create", Primary: promptRef("p1"), BaseCommit: base.Commit(),
			Build: func(s objectstore.Snapshot) (objectstore.ChangeSet, error) {
				built = append(built, s.Commit())
				return objectstore.ChangeSet{Upserts: []core.Object{h.Prompt(s, "p1", "text\n")}}, nil
			},
		})
		if err != nil {
			t.Fatalf("Mutate: %v", err)
		}
		if len(built) == 0 || built[0] != base.Commit() {
			t.Errorf("Build saw snapshots %v, want the first at BaseCommit %s", built, base.Commit())
		}
		if res.ChangeCommit == "" || res.MergeCommit == "" {
			t.Errorf("CommitResult = %+v, want both commits set", res)
		}
		now := head(t, h)
		if now.Commit() != res.MergeCommit {
			t.Errorf("head is %s, want MergeCommit %s", now.Commit(), res.MergeCommit)
		}
		if now.Commit() == base.Commit() {
			t.Error("head did not move")
		}
		o, ok := now.Get(promptRef("p1"))
		if !ok {
			t.Fatal("the created object is not in the head snapshot")
		}
		if o.Ref() != promptRef("p1") {
			t.Errorf("Get returned %v", o.Ref())
		}
		// Snapshots are immutable: the one taken before the write and the
		// one read again at that commit do not show the new object.
		if _, ok := base.Get(promptRef("p1")); ok {
			t.Error("the snapshot taken before the write shows the new object")
		}
		old, err := h.Store.At(ctx, base.Commit())
		if err != nil {
			t.Fatalf("At(base): %v", err)
		}
		if _, ok := old.Get(promptRef("p1")); ok {
			t.Error("At(base) shows the new object")
		}
		if len(old.List(core.KindPrompt)) != 0 {
			t.Error("At(base).List shows the new object")
		}
	})

	t.Run("BuildErrorAborts", func(t *testing.T) {
		h := newHarness(t)
		base := head(t, h)
		check := func(t *testing.T, buildErr error) error {
			t.Helper()
			_, err := h.Store.Mutate(ctx, objectstore.Mutation{
				Actor: bob, Verb: "create", Primary: promptRef("p1"), BaseCommit: base.Commit(),
				Build: func(objectstore.Snapshot) (objectstore.ChangeSet, error) {
					return objectstore.ChangeSet{}, buildErr
				},
			})
			if now := head(t, h); now.Commit() != base.Commit() {
				t.Errorf("head moved to %s although Build failed", now.Commit())
			}
			return err
		}
		requireErr[*errs.ValidationError](t, check(t, &errs.ValidationError{Fields: []errs.FieldError{{Path: "spec.text"}}}))
		requireErr[*errs.ForbiddenError](t, check(t, &errs.ForbiddenError{}))
		requireErr[*errs.AlreadyExistsError](t, check(t, &errs.AlreadyExistsError{Ref: promptRef("p1")}))
	})

	t.Run("ListSortedByName", func(t *testing.T) {
		h := newHarness(t)
		for _, name := range []string{"pb", "pc", "pa"} {
			save(t, h, alice, "create", prompt(h, name, "text\n"))
		}
		var names []string
		for _, e := range head(t, h).List(core.KindPrompt) {
			if e.Error != nil || e.Object == nil {
				t.Fatalf("List entry %+v, want an object and no error", e)
			}
			if e.Object.Ref().Kind != core.KindPrompt {
				t.Errorf("List(Prompt) returned %v", e.Object.Ref())
			}
			names = append(names, e.Object.Ref().Name)
		}
		if want := []string{"pa", "pb", "pc"}; !equalStrings(names, want) {
			t.Errorf("List names = %v, want %v", names, want)
		}
		if got := head(t, h).List(core.KindWorker); len(got) != 0 {
			t.Errorf("List(Worker) = %d entries, want none", len(got))
		}
	})

	t.Run("GitMeta", func(t *testing.T) {
		// Created / updated by come from the commits that touched the object
		// (FR-033); the acting person is the IdP subject (docs/05 §8.3).
		h := newHarness(t)
		save(t, h, alice, "create", prompt(h, "p1", "one\n"))
		meta := func() objectstore.GitMeta {
			for _, e := range head(t, h).List(core.KindPrompt) {
				if e.Object.Ref().Name == "p1" {
					return e.Meta
				}
			}
			t.Fatal("p1 is not listed")
			return objectstore.GitMeta{}
		}
		if m := meta(); m.CreatedBy != alice.Subject || m.UpdatedBy != alice.Subject {
			t.Errorf("after create: created by %q, updated by %q, want %q for both", m.CreatedBy, m.UpdatedBy, alice.Subject)
		}
		save(t, h, bob, "update", prompt(h, "p1", "two\n"))
		if m := meta(); m.CreatedBy != alice.Subject || m.UpdatedBy != bob.Subject {
			t.Errorf("after update: created by %q, updated by %q, want %q and %q", m.CreatedBy, m.UpdatedBy, alice.Subject, bob.Subject)
		}
	})

	t.Run("IDs", func(t *testing.T) {
		// Every object has a stable id that an update does not change
		// (DM-INV-43); IDOf and NameOf are inverse.
		h := newHarness(t)
		save(t, h, alice, "create", prompt(h, "p1", "one\n"))
		save(t, h, alice, "create", prompt(h, "p2", "one\n"))
		s := head(t, h)
		id1, ok1 := s.IDOf(core.KindPrompt, "p1")
		id2, ok2 := s.IDOf(core.KindPrompt, "p2")
		if !ok1 || !ok2 || id1 == "" || id2 == "" || id1 == id2 {
			t.Fatalf("IDOf = %q (%v), %q (%v), want two different ids", id1, ok1, id2, ok2)
		}
		if name, ok := s.NameOf(core.KindPrompt, id1); !ok || name != "p1" {
			t.Errorf("NameOf(%q) = %q, %v, want p1", id1, name, ok)
		}
		if _, ok := s.IDOf(core.KindPrompt, "absent"); ok {
			t.Error("IDOf of an absent object reports ok")
		}
		if _, ok := s.IDOf(core.KindModel, "p1"); ok {
			t.Error("IDOf finds a Prompt under kind Model")
		}
		if _, ok := s.NameOf(core.KindPrompt, "no-such-id"); ok {
			t.Error("NameOf of an unknown id reports ok")
		}
		save(t, h, bob, "update", prompt(h, "p1", "two\n"))
		if id, _ := head(t, h).IDOf(core.KindPrompt, "p1"); id != id1 {
			t.Errorf("the id changed on update: %q then %q", id1, id)
		}
	})

	t.Run("Indexes", func(t *testing.T) {
		h := newHarness(t)
		for _, m := range []string{"m1", "m2"} {
			save(t, h, alice, "create", change{ref(core.KindModel, m), func(s objectstore.Snapshot) core.Object { return h.Model(s, m) }})
		}
		for _, e := range []string{"e1", "e2"} {
			save(t, h, alice, "create", change{ref(core.KindEndpoint, e), func(s objectstore.Snapshot) core.Object { return h.Endpoint(s, e) }})
		}
		save(t, h, alice, "create", change{ref(core.KindWorker, "w1"), func(s objectstore.Snapshot) core.Object {
			return h.Worker(s, "w1", []string{"m1", "m2"}, []string{"e1"})
		}})
		save(t, h, alice, "create", change{ref(core.KindWorker, "w2"), func(s objectstore.Snapshot) core.Object {
			return h.Worker(s, "w2", []string{"m1"}, nil)
		}})
		s := head(t, h)
		worker := func(name string) core.ObjectRef { return ref(core.KindWorker, name) }
		model := func(name string) core.ObjectRef { return ref(core.KindModel, name) }
		endpoint := func(name string) core.ObjectRef { return ref(core.KindEndpoint, name) }

		for _, c := range []struct {
			target core.ObjectRef
			want   []core.ObjectRef
		}{
			{model("m1"), []core.ObjectRef{worker("w1"), worker("w2")}},
			{model("m2"), []core.ObjectRef{worker("w1")}},
			{endpoint("e1"), []core.ObjectRef{worker("w1")}},
			{endpoint("e2"), nil},
			{worker("w1"), nil},
			{model("absent"), nil},
		} {
			if got := s.Referrers(c.target); !sameRefs(got, c.want) {
				t.Errorf("Referrers(%v) = %v, want %v", c.target, got, c.want)
			}
		}
		for ep, want := range map[string][]string{"e1": {"w1"}, "e2": nil, "absent": nil} {
			got := append([]string(nil), s.Subscribers(ep)...)
			sort.Strings(got)
			if !equalStrings(got, want) {
				t.Errorf("Subscribers(%q) = %v, want %v", ep, got, want)
			}
		}
		// A Runtime Agent is named <worker>-<model> (FR-071).
		for agent, want := range map[string][2]string{"w1-m1": {"w1", "m1"}, "w1-m2": {"w1", "m2"}, "w2-m1": {"w2", "m1"}} {
			w, m, ok := s.RuntimeAgentOwner(agent)
			if !ok || w != want[0] || m != want[1] {
				t.Errorf("RuntimeAgentOwner(%q) = %q, %q, %v, want %q, %q", agent, w, m, ok, want[0], want[1])
			}
		}
		for _, agent := range []string{"w2-m2", "w1", "absent"} {
			if _, _, ok := s.RuntimeAgentOwner(agent); ok {
				t.Errorf("RuntimeAgentOwner(%q) reports an owner", agent)
			}
		}
		// The Worker's associations name the objects it contains.
		w1, ok := s.Get(worker("w1"))
		if !ok {
			t.Fatal("w1 is not in the snapshot")
		}
		var targets []core.ObjectRef
		for _, a := range w1.Associations() {
			if a.Source != worker("w1") {
				t.Errorf("association %+v: Source is not the containing object", a)
			}
			targets = append(targets, a.Target)
		}
		if want := []core.ObjectRef{model("m1"), model("m2"), endpoint("e1")}; !sameRefs(targets, want) {
			t.Errorf("w1 association targets = %v, want %v", targets, want)
		}
	})

	t.Run("Flags", func(t *testing.T) {
		// Snapshot.Flags has the signature of authz.TargetFlags and agrees
		// with the object's own Flags.
		h := newHarness(t)
		save(t, h, alice, "create", prompt(h, "p1", "one\n"))
		s := head(t, h)
		o, _ := s.Get(promptRef("p1"))
		if got, ok := s.Flags(promptRef("p1")); !ok || got != o.Flags() {
			t.Errorf("Flags = %+v, %v, want %+v", got, ok, o.Flags())
		}
		if _, ok := s.Flags(promptRef("absent")); ok {
			t.Error("Flags of an absent object reports ok")
		}
	})

	t.Run("MutateDelete", func(t *testing.T) {
		h := newHarness(t)
		save(t, h, alice, "create", prompt(h, "p1", "one\n"))
		save(t, h, alice, "create", prompt(h, "p2", "one\n"))
		before := head(t, h)
		res, err := h.Store.Mutate(ctx, objectstore.Mutation{
			Actor: alice, Verb: "delete", Primary: promptRef("p1"), BaseCommit: before.Commit(),
			Build: func(objectstore.Snapshot) (objectstore.ChangeSet, error) {
				return objectstore.ChangeSet{Deletes: []core.ObjectRef{promptRef("p1")}}, nil
			},
		})
		if err != nil {
			t.Fatalf("Mutate: %v", err)
		}
		after := head(t, h)
		if after.Commit() != res.MergeCommit {
			t.Errorf("head is %s, want MergeCommit %s", after.Commit(), res.MergeCommit)
		}
		if _, ok := after.Get(promptRef("p1")); ok {
			t.Error("the deleted object is still in the head snapshot")
		}
		if _, ok := after.Get(promptRef("p2")); !ok {
			t.Error("the delete removed another object")
		}
		if _, ok := before.Get(promptRef("p1")); !ok {
			t.Error("the snapshot taken before the delete lost the object")
		}
	})

	t.Run("ConcurrentChangeToAnotherObjectIsMerged", func(t *testing.T) {
		// A-31: a save branches from the commit the page read and is merged;
		// a concurrent change that does not conflict is no error.
		h := newHarness(t)
		save(t, h, alice, "create", prompt(h, "p0", "zero\n"))
		loaded := head(t, h).Commit()
		first, err := mutate(h, alice, "create", loaded, prompt(h, "px", "x\n"))
		if err != nil {
			t.Fatalf("first Mutate: %v", err)
		}
		var sawOther bool
		second, err := mutate(h, bob, "create", loaded, change{promptRef("py"), func(s objectstore.Snapshot) core.Object {
			if s.Commit() == loaded {
				_, sawOther = s.Get(promptRef("px"))
			}
			return h.Prompt(s, "py", "y\n")
		}})
		if err != nil {
			t.Fatalf("second Mutate from the same base: %v", err)
		}
		if sawOther {
			t.Error("the snapshot at BaseCommit shows the concurrent change")
		}
		now := head(t, h)
		if now.Commit() != second.MergeCommit || second.MergeCommit == first.MergeCommit {
			t.Errorf("head is %s; first merge %s, second merge %s", now.Commit(), first.MergeCommit, second.MergeCommit)
		}
		for _, name := range []string{"p0", "px", "py"} {
			if _, ok := now.Get(promptRef(name)); !ok {
				t.Errorf("%s is missing from the merged head", name)
			}
		}
	})

	t.Run("ConcurrentChangeToTheSameLinesConflicts", func(t *testing.T) {
		// A-31: the merge conflict fails the save with an error naming the
		// conflict, the change commit and the commit it tried to merge into;
		// nothing is merged.
		h := newHarness(t)
		save(t, h, alice, "create", prompt(h, "p1", "original\n"))
		loaded := head(t, h).Commit()
		first, err := mutate(h, alice, "update", loaded, prompt(h, "p1", "changed by alice\n"))
		if err != nil {
			t.Fatalf("first Mutate: %v", err)
		}
		_, err = mutate(h, bob, "update", loaded, prompt(h, "p1", "changed by bob\n"))
		conflict := typedErr[*errs.MergeConflictError](t, err)
		if len(conflict.Conflicts) == 0 {
			t.Error("MergeConflictError.Conflicts is empty")
		}
		if conflict.ChangeCommit == "" || conflict.ChangeCommit == first.MergeCommit {
			t.Errorf("ChangeCommit = %q, want the commit of the refused change", conflict.ChangeCommit)
		}
		if conflict.TargetCommit != first.MergeCommit {
			t.Errorf("TargetCommit = %s, want the head it tried to merge into, %s", conflict.TargetCommit, first.MergeCommit)
		}
		if now := head(t, h); now.Commit() != first.MergeCommit {
			t.Errorf("head moved to %s although the merge conflicted", now.Commit())
		}
	})

	t.Run("UnknownBaseCommit", func(t *testing.T) {
		h := newHarness(t)
		_, err := mutate(h, alice, "create", "0123456789abcdef0123456789abcdef01234567", prompt(h, "p1", "x\n"))
		v := typedErr[*errs.ValidationError](t, err)
		if !hasFieldCode(v, errs.CodeUnknownCommit) {
			t.Errorf("fields = %+v, want code %s", v.Fields, errs.CodeUnknownCommit)
		}
	})

	t.Run("BuildOnceRevalidateOnMergedTree", func(t *testing.T) {
		// Build runs once, at BaseCommit; Revalidate runs on the merged tree,
		// which holds the concurrent change and this one (D-Q-47).
		h := newHarness(t)
		loaded := head(t, h).Commit()
		first := save(t, h, alice, "create", prompt(h, "px", "x\n"))
		builds, revalidations := 0, 0
		res, err := h.Store.Mutate(ctx, objectstore.Mutation{
			Actor: bob, Verb: "create", Primary: promptRef("py"), BaseCommit: loaded,
			Build: func(s objectstore.Snapshot) (objectstore.ChangeSet, error) {
				builds++
				return objectstore.ChangeSet{Upserts: []core.Object{h.Prompt(s, "py", "y\n")}}, nil
			},
			Revalidate: func(s objectstore.Snapshot) ([]core.Manifest, error) {
				revalidations++
				_, hasX := s.Get(promptRef("px"))
				_, hasY := s.Get(promptRef("py"))
				if !hasX || !hasY {
					t.Errorf("merged snapshot: px %v, py %v; want both", hasX, hasY)
				}
				return nil, nil
			},
		})
		if err != nil {
			t.Fatalf("Mutate: %v", err)
		}
		if builds != 1 || revalidations != 1 {
			t.Errorf("Build ran %d times, Revalidate %d times; want 1 and 1", builds, revalidations)
		}
		if res.MergeCommit == first.MergeCommit || head(t, h).Commit() != res.MergeCommit {
			t.Errorf("MergeCommit %s is not the new head", res.MergeCommit)
		}
	})

	t.Run("RevalidateFailureIsNotPushed", func(t *testing.T) {
		// A clean merge whose merged tree fails validation: 422
		// mergeValidationFailed naming the change and target commits;
		// the head does not move.
		h := newHarness(t)
		loaded := head(t, h).Commit()
		first := save(t, h, alice, "create", prompt(h, "px", "x\n"))
		_, err := h.Store.Mutate(ctx, objectstore.Mutation{
			Actor: bob, Verb: "create", Primary: promptRef("py"), BaseCommit: loaded,
			Build: func(s objectstore.Snapshot) (objectstore.ChangeSet, error) {
				return objectstore.ChangeSet{Upserts: []core.Object{h.Prompt(s, "py", "y\n")}}, nil
			},
			Revalidate: func(objectstore.Snapshot) ([]core.Manifest, error) {
				return nil, &errs.ValidationError{Fields: []errs.FieldError{{Path: "metadata.name", Code: "duplicate"}}}
			},
		})
		v := typedErr[*errs.ValidationError](t, err)
		if !hasFieldCode(v, errs.CodeMergeValidationFailed) || !hasFieldCode(v, "duplicate") {
			t.Errorf("fields = %+v, want %s and the violated rule", v.Fields, errs.CodeMergeValidationFailed)
		}
		if v.ChangeCommit == "" || v.TargetCommit != first.MergeCommit {
			t.Errorf("ChangeCommit %q, TargetCommit %q; want the change and %s", v.ChangeCommit, v.TargetCommit, first.MergeCommit)
		}
		if now := head(t, h); now.Commit() != first.MergeCommit {
			t.Errorf("head moved to %s although revalidation failed", now.Commit())
		}
	})
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// sameRefs compares two lists of refs as sets.
func sameRefs(a, b []core.ObjectRef) bool {
	key := func(refs []core.ObjectRef) []string {
		out := make([]string, len(refs))
		for i, r := range refs {
			out[i] = string(r.Kind) + "/" + r.Name
		}
		sort.Strings(out)
		return out
	}
	return equalStrings(key(a), key(b))
}
