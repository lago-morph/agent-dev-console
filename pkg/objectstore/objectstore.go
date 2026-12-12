package objectstore

import (
	"context"
	"time"

	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
	"github.com/lago-morph/agent-dev-console/pkg/runtime"
)

// Snapshot is the immutable view of the console objects in the tree of one
// commit of the GitOps repo.
type Snapshot interface {
	Commit() core.CommitSHA
	Get(ref core.ObjectRef) (core.Object, bool)
	// List returns the objects of a kind, sorted by name.
	List(kind core.Kind) []Entry
	// Referrers returns the objects that reference target.
	Referrers(target core.ObjectRef) []core.ObjectRef
	// RuntimeAgentOwner returns the Worker and Model of a Runtime Agent name
	// (<worker>-<model>).
	RuntimeAgentOwner(runtimeAgentName string) (worker, model string, ok bool)
	// IDOf and NameOf map between the name and the stable id of an object
	// (DM-INV-43).
	IDOf(kind core.Kind, name string) (id string, ok bool)
	NameOf(kind core.Kind, id string) (name string, ok bool)
	// Subscribers returns the Workers whose endpointRefs contain the Endpoint.
	Subscribers(endpoint string) []string
	// Flags returns the flags of an object; it has the signature of
	// authz.TargetFlags.
	Flags(ref core.ObjectRef) (core.Flags, bool)
}

// Entry is one object of a Snapshot listing.
type Entry struct {
	Object core.Object
	Meta   GitMeta
	// Error is the decode error of an out-of-band manifest
	// (*errs.ValidationError with code EnvelopeInvalid,
	// UnsupportedSchemaVersion or InvalidSpec).
	Error error
}

// GitMeta is what the git history says about one object file: created /
// updated by + at, and the last commit touching the file (FR-033). The docs
// name this type (docs/04 §4.2.3) without fields; the fields are that list.
type GitMeta struct {
	CreatedBy  string // IdP subject of the commit that created the file
	CreatedAt  time.Time
	UpdatedBy  string // IdP subject of the last commit touching the file
	UpdatedAt  time.Time
	LastCommit core.CommitSHA
}

// ObjectStore is the facade of the GitOps repo (docs/04 §3.4, §4.2.3): git
// only. Reads come from the tree at a commit; a write is a change commit on a
// branch from the caller's BaseCommit, merged into gitops.branch (A-31). The
// store is started (initial clone done) before any method is called.
type ObjectStore interface {
	// Head returns the snapshot at the current head of gitops.branch. Errors:
	// *errs.UnavailableError{git}.
	Head(ctx context.Context) (Snapshot, error)
	// At returns the snapshot at a commit a page was loaded from (A-31).
	// Errors: *errs.NotFoundError (unknown commit), *errs.UnavailableError{git}.
	At(ctx context.Context, commit core.CommitSHA) (Snapshot, error)
	// Mutate builds the change against the tree at m.BaseCommit, commits it on
	// a branch from BaseCommit, merges it into gitops.branch and pushes: one
	// change commit per mutation (FR-131). Errors: those of m.Build;
	// *errs.MergeConflictError (nothing pushed); *errs.UnavailableError{git}.
	Mutate(ctx context.Context, m Mutation) (CommitResult, error)
}

// Mutation is one write. Actor is authenticated; BaseCommit is known to the
// store; Build is deterministic.
type Mutation struct {
	Actor core.Principal
	// Verb is "create" | "update" | "delete" | "set-flags" | "write-value"
	// (docs/05 §8.3).
	Verb    string
	Primary core.ObjectRef
	// BaseCommit is the commit the page read (A-31).
	BaseCommit core.CommitSHA
	// Build computes the change set from the snapshot at BaseCommit; it calls
	// validation and the PolicyEngine and returns *errs.ValidationError /
	// *errs.ForbiddenError / *errs.AlreadyExistsError to abort. The generated
	// manifests are added to the change set; after a clean merge they are
	// rebuilt and validated on the merged tree (D-Q-47).
	Build   func(s Snapshot) (ChangeSet, error)
	Summary string
}

// ChangeSet is what one Mutation changes in the tree.
type ChangeSet struct {
	Upserts   []core.Object
	Deletes   []core.ObjectRef
	Generated []runtime.Manifest // docs/00 §19.5
}

// CommitResult is the result of a Mutation.
type CommitResult struct {
	ChangeCommit core.CommitSHA
	MergeCommit  core.CommitSHA // new head of gitops.branch
}

// MergeConflictError (409 mergeConflict, A-31) names what the console
// reports: the conflicts, the change commit and the target commit. It is the
// typed error of package errs.
type MergeConflictError = errs.MergeConflictError
