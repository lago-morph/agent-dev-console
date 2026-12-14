package objectstore

import (
	"context"
	"time"

	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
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
	CreatedBy string // IdP subject of the commit that created the file
	CreatedAt time.Time
	UpdatedBy string // IdP subject of the last commit touching the file
	UpdatedAt time.Time
	// LastCommit is the last change commit (not a merge commit) that touched
	// the file; CreatedBy / UpdatedBy are the Console-Actor trailers of change
	// commits (provisional R0 decision, bead adc-mee).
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
	// change commit per mutation (FR-131).
	//
	// Order (provisional R0 decision, bead adc-mee; docs/04 §3.2 step 8,
	// D-Q-47): m.Build runs exactly once, on the snapshot at BaseCommit; it is
	// never re-run against a newer tree. After a merge without conflict,
	// m.Revalidate runs on the snapshot of the merged tree (also when the
	// merge was a fast-forward) and its Generated set replaces the one from
	// Build in what is pushed; the merged result is pushed only if it
	// succeeds. A push rejected because the remote moved is retried by
	// fetching and merging again, followed by Revalidate again.
	//
	// Errors: those of m.Build (*errs.ValidationError, *errs.ForbiddenError,
	// *errs.AlreadyExistsError, *errs.UnsupportedError,
	// *errs.UnavailableError); *errs.ValidationError with a field code
	// errs.CodeUnknownCommit when BaseCommit is not known to the store;
	// *errs.MergeConflictError (nothing pushed); *errs.ValidationError with
	// field code errs.CodeMergeValidationFailed and ChangeCommit /
	// TargetCommit set when Revalidate fails (nothing pushed);
	// *errs.UnavailableError{git}.
	Mutate(ctx context.Context, m Mutation) (CommitResult, error)
}

// Mutation is one write. Actor is authenticated; BaseCommit is known to the
// store; Build and Revalidate are deterministic.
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
	// *errs.ForbiddenError / *errs.AlreadyExistsError to abort. A create of a
	// name that exists at BaseCommit is *errs.AlreadyExistsError; a name
	// created by another commit after BaseCommit is caught by Revalidate on
	// the merged tree (docs/07 IT-API-56). ChangeSet.Generated is the complete
	// desired set of generated manifests for the tree after the change.
	Build func(s Snapshot) (ChangeSet, error)
	// Revalidate re-runs the save validation (docs/04 §3.2 step 5) on the
	// merged tree and returns the complete set of generated manifests for it
	// (D-Q-47). It returns *errs.ValidationError naming the violated rule;
	// the store adds the field code errs.CodeMergeValidationFailed and the
	// change and target commits. nil means: validate nothing, keep the
	// Generated set of Build (only for tests and fakes).
	Revalidate func(merged Snapshot) ([]core.Manifest, error)
	Summary    string
}

// ChangeSet is what one Mutation changes in the tree.
type ChangeSet struct {
	Upserts []core.Object
	Deletes []core.ObjectRef
	// Generated is the complete desired set of generated manifests (docs/04
	// §3.6, docs/00 §19.5): files under console/generated/ that it does not
	// contain are deleted in the same commit.
	Generated []core.Manifest
}

// CommitResult is the result of a Mutation.
//
// When gitops.branch had not moved since BaseCommit the merge may be a
// fast-forward and MergeCommit equals ChangeCommit; callers must not assume
// they differ (provisional R0 decision, bead adc-mee).
type CommitResult struct {
	ChangeCommit core.CommitSHA
	MergeCommit  core.CommitSHA // new head of gitops.branch; X-ADC-Commit
}

// MergeConflictError (409 mergeConflict, A-31) names what the console
// reports: the conflicts, the change commit and the target commit. It is the
// typed error of package errs.
type MergeConflictError = errs.MergeConflictError
