package store

import (
	"context"
	"path"

	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/objectstore"
)

// ConsoleActor is the actor of the commits the console makes by itself
// (docs/05 §8.3: regenerate; §8.2: init).
const ConsoleActor = "console"

// readme is console/README.md (docs/05 §8.1, §8.2).
const readme = "# Managed by the console — do not edit\n\n" +
	"The agent-dev-console writes every file below this directory. Changes made here by hand\n" +
	"may be overwritten.\n"

// Start makes the initial clone, checks that the console may push to
// gitops.branch and, if gitops.path is empty, commits the initial layout of
// docs/05 §8.2: README.md and a .gitkeep in every kind directory, message
// "init console repository by console" (docs/04 §9.5 step 3). A path with
// any file in it is left as it is. Errors: *errs.UnavailableError{git}
// (unreachable, credentials refused, no push permission),
// *errs.TimeoutError.
func (s *Store) Start(ctx context.Context) error {
	head, err := s.w.Open(ctx)
	if err != nil {
		return err
	}
	if err := s.w.CheckPush(ctx, head); err != nil {
		return err
	}
	empty := head == ""
	if !empty {
		tree, err := s.w.ReadTree(ctx, head)
		if err != nil {
			return err
		}
		empty = len(tree) == 0
	}
	if empty {
		if head, err = s.bootstrap(ctx, head); err != nil {
			return err
		}
	}
	s.setHead(head)
	return nil
}

func (s *Store) bootstrap(ctx context.Context, head core.CommitSHA) (core.CommitSHA, error) {
	writes := map[string][]byte{s.w.Path() + "/README.md": []byte(readme)}
	for _, k := range kinds {
		writes[path.Dir(s.cfg.Codec.Path(k, "id"))+"/.gitkeep"] = []byte{}
	}
	change, err := s.w.CommitOnBranch(ctx, head, objectstore.Commit{
		Writes:  writes,
		Message: objectstore.CommitMessage{Verb: "init", Name: "console repository", ActorSubject: ConsoleActor},
	})
	if err != nil {
		return "", err
	}
	return s.w.MergeAndPush(ctx, change)
}

// Regenerate commits the difference between the generated manifests at the
// head and the complete set generate computes (start-up, docs/05 §8.1,
// §8.3 verb regenerate, Console-Actor console; docs/02 Q-56, FR-139). It
// makes no commit when nothing differs and returns the head then. generate
// runs on the head and again, like Mutation.Revalidate, on the merged tree.
func (s *Store) Regenerate(ctx context.Context, generate func(objectstore.Snapshot) ([]core.Manifest, error)) (core.CommitSHA, error) {
	h, err := s.Head(ctx)
	if err != nil {
		return "", err
	}
	head := h.(*snapshot)
	want, err := generate(head)
	if err != nil {
		return "", err
	}
	diff, err := s.generatedFiles(head.generated, want)
	if err != nil {
		return "", err
	}
	if diff.Empty() {
		return head.commit, nil
	}
	res, err := s.Mutate(ctx, objectstore.Mutation{
		Actor:      core.Principal{Subject: ConsoleActor},
		Verb:       "regenerate",
		Primary:    core.ObjectRef{Name: "generated manifests"},
		BaseCommit: head.commit,
		Build: func(objectstore.Snapshot) (objectstore.ChangeSet, error) {
			return objectstore.ChangeSet{Generated: want}, nil
		},
		Revalidate: generate,
	})
	return res.MergeCommit, err
}
