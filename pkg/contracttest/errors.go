package contracttest

import (
	"errors"
	"testing"

	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
)

// errTypes returns the names of the typed errors of docs/04 §4.1 that err
// matches with errors.As.
func errTypes(err error) []string {
	var out []string
	match := func(ok bool, name string) {
		if ok {
			out = append(out, name)
		}
	}
	match(errors.As(err, new(*errs.NotFoundError)), "NotFoundError")
	match(errors.As(err, new(*errs.AlreadyExistsError)), "AlreadyExistsError")
	match(errors.As(err, new(*errs.MergeConflictError)), "MergeConflictError")
	match(errors.As(err, new(*errs.ValidationError)), "ValidationError")
	match(errors.As(err, new(*errs.ForbiddenError)), "ForbiddenError")
	match(errors.As(err, new(*errs.InUseError)), "InUseError")
	match(errors.As(err, new(*errs.UnavailableError)), "UnavailableError")
	match(errors.As(err, new(*errs.TimeoutError)), "TimeoutError")
	match(errors.As(err, new(*errs.UnsupportedError)), "UnsupportedError")
	match(errors.As(err, new(*errs.RuntimeRejectedError)), "RuntimeRejectedError")
	match(errors.As(err, new(*errs.UnauthenticatedError)), "UnauthenticatedError")
	match(errors.As(err, new(*errs.PreconditionRequiredError)), "PreconditionRequiredError")
	return out
}

// requireErr fails the test unless err matches the typed error T and no other
// typed error (docs/04 §4.1: "errors.As matches exactly one of these types").
func requireErr[T error](t *testing.T, err error) {
	t.Helper()
	_ = typedErr[T](t, err)
}

// typedErr is requireErr that also returns the matched error.
func typedErr[T error](t *testing.T, err error) T {
	t.Helper()
	var target T
	if err == nil {
		t.Fatalf("got no error, want %T", target)
	}
	if !errors.As(err, &target) {
		t.Fatalf("got error %T (%v), want %T", err, err, target)
	}
	if types := errTypes(err); len(types) != 1 {
		t.Fatalf("error %v matches %v, want exactly one typed error", err, types)
	}
	return target
}
