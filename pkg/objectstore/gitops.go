package objectstore

import (
	"context"

	"github.com/lago-morph/agent-dev-console/pkg/core"
)

// GitOpsWriter is the git side of the ObjectStore (internal to it; docs/04
// §4.2.4). It is backend-independent: file contents come from the
// ObjectCodec. Author and committer are the console's git identity
// (gitops.commitAuthor), never the user. Whether the temporary branch is
// pushed to the remote or kept local is an implementation detail. A push
// rejected because the remote branch moved after the merge is retried by
// fetching and merging again.
type GitOpsWriter interface {
	// Fetch updates the local clone and returns the head of gitops.branch.
	// Errors: *errs.UnavailableError{git}.
	Fetch(ctx context.Context) (core.CommitSHA, error)
	// CommitOnBranch creates a branch from base, writes the files and commits
	// (A-31); the new commit's parent is base. Paths are under the repo
	// layout (else *errs.ValidationError); content is canonical (docs/05
	// §8.1). Errors: *errs.UnavailableError{git}.
	CommitOnBranch(ctx context.Context, base core.CommitSHA, c Commit) (core.CommitSHA, error)
	// MergeAndPush merges the change commit into gitops.branch and pushes,
	// and returns the new head. On conflict it returns
	// *errs.MergeConflictError naming the conflict, the change commit and the
	// target commit. Errors: also *errs.UnavailableError{git}.
	MergeAndPush(ctx context.Context, change core.CommitSHA) (core.CommitSHA, error)
	// ReadTree returns all manifests at a commit that exists locally, keyed
	// by path. Errors: *errs.NotFoundError.
	ReadTree(ctx context.Context, at core.CommitSHA) (map[string][]byte, error)
}

// Commit is the content of one change commit.
type Commit struct {
	// Writes maps path → manifest: console objects as encoded by the
	// ObjectCodec; generated manifests under console/generated/.
	Writes  map[string][]byte
	Deletes []string
	Message CommitMessage
}

// CommitMessage holds the parts of the commit message, whose format is
// docs/05 §8.3: subject "<verb> <kind>/<name> by <idp-subject>", an optional
// summary, and the trailers Console-Actor, Console-Change-Id, Console-Action
// and Console-Trace-Id.
type CommitMessage struct {
	Verb, Kind, Name, ActorSubject, Summary, TraceID, ChangeID, Action string
}
