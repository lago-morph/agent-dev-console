// Package errs holds the typed errors of the internal interfaces (docs/04
// §4.1). Every interface method returns either nil or an error for which
// errors.As matches exactly one of these types; the API layer maps them to
// RFC 7807 problems (docs/04 §4.3.3). Error types the docs mark Withdrawn
// (Conflict, NotReady, Referenced, ExternallyManaged, ValueReadOnly,
// OverwriteRequired, SecretLeak, TooMany, CSRF, AuditWrite) do not exist.
//
// A violated method precondition that is caller input (e.g. a GitOpsWriter
// path outside gitops.path) is a *ValidationError. Every method takes a
// context and honours cancellation; on expiry of the deadline it returns
// *TimeoutError.
package errs

import (
	"fmt"
	"strings"
	"time"

	"github.com/lago-morph/agent-dev-console/pkg/core"
)

// NotFoundError: the object does not exist (HTTP 404).
type NotFoundError struct {
	Ref core.ObjectRef
}

func (e *NotFoundError) Error() string {
	return fmt.Sprintf("%s %q not found", e.Ref.Kind, e.Ref.Name)
}

// AlreadyExistsError: create of an existing name (HTTP 409 alreadyExists).
type AlreadyExistsError struct {
	Ref core.ObjectRef
}

func (e *AlreadyExistsError) Error() string {
	return fmt.Sprintf("%s %q already exists", e.Ref.Kind, e.Ref.Name)
}

// MergeConflictError: the git merge of the change commit into gitops.branch
// had conflicts (A-31; HTTP 409 mergeConflict, whose body names the conflict,
// the change commit and the target commit). Nothing was pushed.
type MergeConflictError struct {
	Conflicts    []string       // conflicting paths / hunks as reported by git
	ChangeCommit core.CommitSHA // the commit of the change
	TargetCommit core.CommitSHA // the commit it attempted to merge into
}

func (e *MergeConflictError) Error() string {
	return fmt.Sprintf("merge of %s into %s has conflicts: %s",
		e.ChangeCommit, e.TargetCommit, strings.Join(e.Conflicts, ", "))
}

// FieldError is one invalid field of a *ValidationError.
type FieldError struct {
	Path    string `json:"path"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Field codes of FieldError.Code that docs/04 §4.1 and §4.2.5 name. Other
// rules (FR-030, FR-035, FR-072, the DM-INV rules, duplicate name / Runtime
// Agent id) use codes the docs do not name; they are not listed here.
const (
	CodeCredentialRequired       = "CredentialRequired"       // DM-INV-33
	CodeCredentialForbidden      = "CredentialForbidden"      // DM-INV-33
	CodeCredentialTypeMismatch   = "CredentialTypeMismatch"   // DM-INV-34
	CodeReservedName             = "ReservedName"             // DM-INV-39
	CodeAuthHeaderNotForwardable = "AuthHeaderNotForwardable" // DM-INV-42
	CodePromptTooLarge           = "PromptTooLarge"           // 64 KiB, DM-INV-20
	CodeCredentialSlotInvalid    = "CredentialSlotInvalid"    // not exactly one of credentialRef / secretRef (docs/00 §19.2)
	CodeModelNotAvailable        = "ModelNotAvailable"        // DM-INV-41
	CodeFieldNotAvailable        = "FieldNotAvailable"        // DM-INV-41
	CodeBaseURLRequired          = "BaseUrlRequired"          // A-30
	CodeMergeValidationFailed    = "mergeValidationFailed"    // validation failed on the merged tree (D-Q-47); ValidationError.ChangeCommit / TargetCommit are set
	CodeUnknownCommit            = "UnknownCommit"            // Mutation.BaseCommit is not known to the ObjectStore (provisional R0 decision, adc-mee)
	CodeEnvelopeInvalid          = "EnvelopeInvalid"          // ObjectCodec.Decode
	CodeUnsupportedSchemaVersion = "UnsupportedSchemaVersion" // ObjectCodec.Decode
	CodeInvalidSpec              = "InvalidSpec"              // ObjectCodec.Decode
)

// ValidationError: the input is invalid (HTTP 422).
type ValidationError struct {
	Fields []FieldError
	// ChangeCommit and TargetCommit are set only for a failed validation of
	// the merged tree (field code CodeMergeValidationFailed, D-Q-47): the
	// commit of the change and the commit it attempted to merge into. The
	// API reports them in the Problem's mergeConflict object.
	ChangeCommit, TargetCommit core.CommitSHA
}

func (e *ValidationError) Error() string {
	parts := make([]string, len(e.Fields))
	for i, f := range e.Fields {
		parts[i] = fmt.Sprintf("%s: %s (%s)", f.Path, f.Message, f.Code)
	}
	return "validation failed: " + strings.Join(parts, "; ")
}

// ReasonCode is the reason of one PolicyEngine denial (docs/04 §4.2.2). The
// codes are the constants of package authz.
type ReasonCode string

// DenialReason is one violation found by the PolicyEngine (docs/04 §4.2.2).
// It is defined here, and aliased as authz.DenialReason, so that this package
// does not import package authz.
type DenialReason struct {
	Code ReasonCode
	// Resource is the resource carrying the flag; for adminRelate it is the
	// containing object holding the relationship.
	Resource core.ObjectRef
	// Association is set for adminConnect, adminRelate (the locked
	// association) and flagsAdminOnly on an association.
	Association *core.Association
}

// ForbiddenError: PolicyEngine denial (FR-023; HTTP 403).
type ForbiddenError struct {
	Reasons []DenialReason
}

func (e *ForbiddenError) Error() string {
	parts := make([]string, len(e.Reasons))
	for i, r := range e.Reasons {
		parts[i] = fmt.Sprintf("%s on %s %q", r.Code, r.Resource.Kind, r.Resource.Name)
	}
	return "forbidden: " + strings.Join(parts, "; ")
}

// InUseError: delete of an object that another object references or that
// itself holds a relationship (docs/00 §19.6 Q-46, §20.3; FR-037, FR-200,
// DM-INV-44). Raised for admins too (HTTP 409 inUse, body contains and
// referrers).
type InUseError struct {
	Contains  []core.ObjectRef // objects it references
	Referrers []core.ObjectRef // objects referencing it
}

func (e *InUseError) Error() string {
	return fmt.Sprintf("object is in use: contains %d object(s), referenced by %d object(s)",
		len(e.Contains), len(e.Referrers))
}

// Dependency names what an *UnavailableError says is down.
type Dependency string

// The dependencies of docs/04 §4.1. DependencyRuntime occurs only between the
// generator core and the Runtime Adapter.
const (
	DependencyGit         Dependency = "git"
	DependencyKubernetes  Dependency = "kubernetes"
	DependencySecretStore Dependency = "secretStore"
	DependencyIDP         Dependency = "idp"
	DependencyArgoCD      Dependency = "argocd"
	DependencyRuntime     Dependency = "runtime"
)

// UnavailableError: a dependency is down (HTTP 503).
type UnavailableError struct {
	Dependency Dependency
	RetryAfter time.Duration
}

func (e *UnavailableError) Error() string {
	return fmt.Sprintf("%s is unavailable", e.Dependency)
}

// TimeoutError: the deadline was exceeded (HTTP 504).
type TimeoutError struct {
	Op string
}

func (e *TimeoutError) Error() string {
	return fmt.Sprintf("%s timed out", e.Op)
}

// UnsupportedError: the runtime lacks a capability (adapter capabilities;
// HTTP 422 unsupportedByRuntime).
type UnsupportedError struct {
	Feature string
}

func (e *UnsupportedError) Error() string {
	return fmt.Sprintf("%s is not supported by the runtime", e.Feature)
}

// RuntimeRejectedError: the runtime refused an applied object. It occurs only
// between the Runtime Adapter and the generator core and is never an API
// error. Message is sanitised.
type RuntimeRejectedError struct {
	Code    string
	Message string
}

func (e *RuntimeRejectedError) Error() string {
	return fmt.Sprintf("runtime rejected the object: %s: %s", e.Code, e.Message)
}

// UnauthenticatedError: not logged in, or the login failed (HTTP 401
// unauthenticated). Cause is not unwrapped, so that errors.As matches this
// type only.
type UnauthenticatedError struct {
	Cause error
}

func (e *UnauthenticatedError) Error() string {
	if e.Cause == nil {
		return "unauthenticated"
	}
	return "unauthenticated: " + e.Cause.Error()
}

// PreconditionRequiredError: a write request without baseCommit (A-31;
// HTTP 428 preconditionRequired).
type PreconditionRequiredError struct {
	Field string
}

func (e *PreconditionRequiredError) Error() string {
	return fmt.Sprintf("%s is required", e.Field)
}
