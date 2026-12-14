package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"go.opentelemetry.io/otel/trace"

	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
)

// problemTypeBase is the prefix of the Problem type URI (docs/04 §4.3.3).
const problemTypeBase = "https://adc.dev/problems/"

// The Problem codes of api/openapi.yaml (docs/04 §4.3.3).
const (
	codeUnauthenticated        ProblemCode = "unauthenticated"
	codeForbidden              ProblemCode = "forbidden"
	codeNotFound               ProblemCode = "notFound"
	codeAlreadyExists          ProblemCode = "alreadyExists"
	codeMergeConflict          ProblemCode = "mergeConflict"
	codeInUse                  ProblemCode = "inUse"
	codePreconditionRequired   ProblemCode = "preconditionRequired"
	codeValidation             ProblemCode = "validation"
	codeUnsupportedByRuntime   ProblemCode = "unsupportedByRuntime"
	codeGitUnavailable         ProblemCode = "gitUnavailable"
	codeKubernetesUnavailable  ProblemCode = "kubernetesUnavailable"
	codeSecretStoreUnavailable ProblemCode = "secretStoreUnavailable"
	codeIDPUnavailable         ProblemCode = "idpUnavailable"
	codeTimeout                ProblemCode = "timeout"
	codeInternal               ProblemCode = "internal"
)

// unavailableCodes maps the dependency of an *errs.UnavailableError to its
// Problem code. Dependencies without a code of their own (argocd, runtime)
// are 503 internal.
var unavailableCodes = map[errs.Dependency]ProblemCode{
	errs.DependencyGit:         codeGitUnavailable,
	errs.DependencyKubernetes:  codeKubernetesUnavailable,
	errs.DependencySecretStore: codeSecretStoreUnavailable,
	errs.DependencyIDP:         codeIDPUnavailable,
}

// problemFor maps an error of the internal interfaces (package errs, docs/04
// §4.1) to its RFC 7807 Problem (docs/04 §4.3.3) without type, title,
// instance and traceId, which writeProblem sets. The bool is false for an
// error that is none of the typed errors (a 500, logged by the caller).
func problemFor(err error) (Problem, bool) {
	var (
		notFound   *errs.NotFoundError
		exists     *errs.AlreadyExistsError
		conflict   *errs.MergeConflictError
		invalid    *errs.ValidationError
		forbidden  *errs.ForbiddenError
		inUse      *errs.InUseError
		down       *errs.UnavailableError
		timeout    *errs.TimeoutError
		unsupp     *errs.UnsupportedError
		unauth     *errs.UnauthenticatedError
		precond    *errs.PreconditionRequiredError
		rejected   *errs.RuntimeRejectedError
		notAllowed *methodNotAllowedError
	)
	switch {
	case errors.As(err, &unauth):
		return Problem{Status: http.StatusUnauthorized, Code: codeUnauthenticated, Detail: ptr("Log in to the console.")}, true
	case errors.As(err, &forbidden):
		v := make([]Violation, len(forbidden.Reasons))
		for i, r := range forbidden.Reasons {
			v[i] = Violation{Reason: ViolationReason(r.Code), Resource: objRef(r.Resource)}
			if r.Association != nil {
				a := associationRef(*r.Association)
				v[i].Association = &a
			}
		}
		return Problem{Status: http.StatusForbidden, Code: codeForbidden, Detail: ptr(forbidden.Error()), Violations: &v}, true
	case errors.As(err, &notFound):
		return Problem{Status: http.StatusNotFound, Code: codeNotFound, Detail: ptr(notFound.Error())}, true
	case errors.As(err, &notAllowed):
		// No Problem code names a 405; there is no operation for the method
		// (provisional, docs/owner-review/2026-12-14-orch/adc-b1y.md item 1).
		return Problem{Status: http.StatusMethodNotAllowed, Code: codeNotFound, Detail: ptr(notAllowed.Error())}, true
	case errors.As(err, &exists):
		return Problem{Status: http.StatusConflict, Code: codeAlreadyExists, Detail: ptr(exists.Error())}, true
	case errors.As(err, &conflict):
		conflicts := append([]string{}, conflict.Conflicts...)
		return Problem{Status: http.StatusConflict, Code: codeMergeConflict, Detail: ptr(conflict.Error()),
			MergeConflict: &MergeConflict{
				Conflicts:    &conflicts,
				ChangeCommit: ptr(string(conflict.ChangeCommit)),
				TargetCommit: ptr(string(conflict.TargetCommit)),
			}}, true
	case errors.As(err, &inUse):
		return Problem{Status: http.StatusConflict, Code: codeInUse, Detail: ptr(inUse.Error()),
			Contains: objRefs(inUse.Contains), Referrers: objRefs(inUse.Referrers)}, true
	case errors.As(err, &precond):
		return Problem{Status: http.StatusPreconditionRequired, Code: codePreconditionRequired, Detail: ptr(precond.Error())}, true
	case errors.As(err, &invalid):
		fe := make([]FieldError, len(invalid.Fields))
		for i, f := range invalid.Fields {
			fe[i] = FieldError{Path: ptr(f.Path), Code: ptr(f.Code), Message: ptr(f.Message)}
		}
		p := Problem{Status: http.StatusUnprocessableEntity, Code: codeValidation, Detail: ptr("The request is invalid."), FieldErrors: &fe}
		if invalid.ChangeCommit != "" || invalid.TargetCommit != "" {
			p.MergeConflict = &MergeConflict{
				Conflicts:    &[]string{},
				ChangeCommit: ptr(string(invalid.ChangeCommit)),
				TargetCommit: ptr(string(invalid.TargetCommit)),
			}
		}
		return p, true
	case errors.As(err, &unsupp):
		return Problem{Status: http.StatusUnprocessableEntity, Code: codeUnsupportedByRuntime, Detail: ptr(unsupp.Error())}, true
	case errors.As(err, &down):
		code, ok := unavailableCodes[down.Dependency]
		if !ok {
			code = codeInternal
		}
		return Problem{Status: http.StatusServiceUnavailable, Code: code, Detail: ptr(down.Error())}, true
	case errors.As(err, &timeout), errors.Is(err, context.DeadlineExceeded):
		return Problem{Status: http.StatusGatewayTimeout, Code: codeTimeout, Detail: ptr("The request timed out.")}, true
	case errors.As(err, &rejected):
		// Never an API error (docs/04 §4.1); reaching here is a bug.
		return Problem{Status: http.StatusInternalServerError, Code: codeInternal, Detail: ptr("Internal error.")}, false
	}
	return Problem{Status: http.StatusInternalServerError, Code: codeInternal, Detail: ptr("Internal error.")}, false
}

// methodNotAllowedError: a path of the API without an operation for the
// request method (HTTP 405).
type methodNotAllowedError struct{ method string }

func (e *methodNotAllowedError) Error() string { return "no operation for method " + e.method }

// writeError writes the Problem of err. Errors that are not typed errors
// are logged (never with request bodies) and answered with 500 internal.
func (s *Server) writeError(w http.ResponseWriter, r *http.Request, err error) {
	p, typed := problemFor(err)
	if !typed {
		s.log.ErrorContext(r.Context(), "request failed", slog.String("method", r.Method),
			slog.String("path", r.URL.Path), slog.String("error", err.Error()))
	}
	var down *errs.UnavailableError
	if errors.As(err, &down) && down.RetryAfter > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int((down.RetryAfter+999_999_999)/1_000_000_000)))
	}
	if errors.As(err, new(*methodNotAllowedError)) {
		if allow := w.Header().Get("Allow"); allow == "" {
			w.Header().Set("Allow", "GET")
		}
	}
	writeProblem(w, r, p)
}

// writeProblem completes p with type, title, instance and traceId and writes
// it as application/problem+json.
func writeProblem(w http.ResponseWriter, r *http.Request, p Problem) {
	p.Type = problemTypeBase + string(p.Code)
	p.Title = http.StatusText(p.Status)
	p.Instance = ptr(r.URL.Path)
	p.TraceId = traceID(r.Context())
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(p.Status)
	_ = json.NewEncoder(w).Encode(p)
}

// notImplemented answers an operation that no bead has implemented yet.
func notImplemented(w http.ResponseWriter, r *http.Request) {
	writeProblem(w, r, Problem{Status: http.StatusNotImplemented, Code: codeInternal, Detail: ptr("Not implemented yet.")})
}

// traceID is the trace id of the request's span, or a random one when the
// request is not traced (Problem.traceId is required).
func traceID(ctx context.Context) string {
	if sc := trace.SpanContextFromContext(ctx); sc.HasTraceID() {
		return sc.TraceID().String()
	}
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func objRef(r core.ObjectRef) ObjRef { return ObjRef{Kind: Kind(r.Kind), Name: r.Name} }

func objRefs(rs []core.ObjectRef) *[]ObjRef {
	out := make([]ObjRef, len(rs))
	for i, r := range rs {
		out[i] = objRef(r)
	}
	return &out
}

// associationRef is the API form of one relationship; Target is absent for
// inline prompt text and secretRef slots (zero Target).
func associationRef(a core.Association) AssociationRef {
	out := AssociationRef{Container: objRef(a.Source), Role: a.Role, As: a.AS}
	if a.Target != (core.ObjectRef{}) {
		t := objRef(a.Target)
		out.Target = &t
	}
	return out
}

func ptr[T any](v T) *T { return &v }
