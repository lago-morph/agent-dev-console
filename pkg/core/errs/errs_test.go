package errs

import (
	"errors"
	"fmt"
	"testing"
)

// Every typed error is matched by errors.As as its own type and as no other
// (docs/04 §4.1), also when it is wrapped.
func TestErrorsAsMatchesExactlyOneType(t *testing.T) {
	all := []error{
		&NotFoundError{},
		&AlreadyExistsError{},
		&MergeConflictError{},
		&ValidationError{},
		&ForbiddenError{},
		&InUseError{},
		&UnavailableError{},
		&TimeoutError{},
		&UnsupportedError{},
		&RuntimeRejectedError{},
		&UnauthenticatedError{Cause: &TimeoutError{Op: "login"}},
		&PreconditionRequiredError{},
	}
	matchers := []func(error) bool{
		func(err error) bool { var t *NotFoundError; return errors.As(err, &t) },
		func(err error) bool { var t *AlreadyExistsError; return errors.As(err, &t) },
		func(err error) bool { var t *MergeConflictError; return errors.As(err, &t) },
		func(err error) bool { var t *ValidationError; return errors.As(err, &t) },
		func(err error) bool { var t *ForbiddenError; return errors.As(err, &t) },
		func(err error) bool { var t *InUseError; return errors.As(err, &t) },
		func(err error) bool { var t *UnavailableError; return errors.As(err, &t) },
		func(err error) bool { var t *TimeoutError; return errors.As(err, &t) },
		func(err error) bool { var t *UnsupportedError; return errors.As(err, &t) },
		func(err error) bool { var t *RuntimeRejectedError; return errors.As(err, &t) },
		func(err error) bool { var t *UnauthenticatedError; return errors.As(err, &t) },
		func(err error) bool { var t *PreconditionRequiredError; return errors.As(err, &t) },
	}
	for i, e := range all {
		if e.Error() == "" {
			t.Errorf("%T: empty message", e)
		}
		wrapped := fmt.Errorf("wrapped: %w", e)
		for j, match := range matchers {
			if got, want := match(wrapped), i == j; got != want {
				t.Errorf("%T matched by matcher %d: got %v, want %v", e, j, got, want)
			}
		}
	}
}
