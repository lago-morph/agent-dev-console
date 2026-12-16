package api

import (
	"fmt"
	"net/http"

	"github.com/lago-morph/agent-dev-console/pkg/authz"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
	"github.com/lago-morph/agent-dev-console/pkg/runtime"
)

// The Worker session viewer (docs/00-inputs.md §29; docs/02 FR-242,
// FR-243): the console only reads the runtime's session records.

// sessionScope returns the head tree and the SessionScope of Worker name:
// its Runtime Agents (<worker>-<model> per Model, FR-071) and every Endpoint
// of the tree, so that sessions survive an unsubscription
// (docs/owner-review/2026-12-14-orch/adc-f2v.4.md item 4).
func (s *Server) sessionScope(r *http.Request, name string) (*tree, runtime.SessionScope, error) {
	t, gt, err := s.urlTree(r)
	if err != nil {
		return nil, runtime.SessionScope{}, err
	}
	wk, ok := find(gt.Workers, name)
	if !ok {
		return nil, runtime.SessionScope{}, &errs.NotFoundError{Ref: core.ObjectRef{Kind: core.KindWorker, Name: name}}
	}
	scope := runtime.SessionScope{Worker: wk.Name, RuntimeAgents: []runtime.SessionAgent{}, Endpoints: []string{}}
	for _, ref := range wk.Spec.ModelRefs {
		if m, ok := gt.NameOf(core.KindModel, ref.ID); ok {
			scope.RuntimeAgents = append(scope.RuntimeAgents, runtime.SessionAgent{Name: wk.Name + "-" + m, Model: m})
		}
	}
	for _, e := range gt.Endpoints {
		scope.Endpoints = append(scope.Endpoints, e.Name)
	}
	return t, scope, nil
}

// ListWorkerSessions implements FR-242: the session metadata, for anyone who
// may view the Worker.
func (s *Server) ListWorkerSessions(w http.ResponseWriter, r *http.Request, name ObjectName) {
	t, scope, err := s.sessionScope(r, name)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	list, err := s.d.Sessions.ListSessions(r.Context(), scope)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	out := WorkerSessionList{Worker: name, Items: make([]WorkerSessionSummary, 0, len(list))}
	for _, ss := range list {
		out.Items = append(out.Items, sessionSummary(ss))
	}
	w.Header().Set("X-ADC-Commit", string(t.commit))
	writeJSON(w, http.StatusOK, out)
}

// GetWorkerSession implements FR-243: the transcript (format json) or the
// JSONL download (format jsonl), only for a caller the PolicyEngine lets
// update the Worker (docs/00 §29 item 2; an admin acting as user is decided
// as a user, FR-241).
func (s *Server) GetWorkerSession(w http.ResponseWriter, r *http.Request, name ObjectName, id string, p GetWorkerSessionParams) {
	format := GetWorkerSessionParamsFormatJson
	if p.Format != nil {
		format = *p.Format
	}
	if !format.Valid() {
		s.writeError(w, r, &errs.ValidationError{Fields: []errs.FieldError{{Path: "format", Code: "InvalidParameter", Message: "format is json or jsonl"}}})
		return
	}
	t, scope, err := s.sessionScope(r, name)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	ref := core.ObjectRef{Kind: core.KindWorker, Name: name}
	o, _, ok := t.get(ref)
	if !ok {
		s.writeError(w, r, &errs.NotFoundError{Ref: ref})
		return
	}
	if d := s.d.Policy.AuthorizeChange(principal(r.Context()), o, o, authz.TargetFlags(t.g.Flags)); !d.Allowed {
		s.writeError(w, r, &errs.ForbiddenError{Reasons: d.Reasons})
		return
	}
	ses, err := s.d.Sessions.GetSession(r.Context(), scope, id)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	w.Header().Set("X-ADC-Commit", string(t.commit))
	if format == GetWorkerSessionParamsFormatJsonl {
		w.Header().Set("Content-Type", "application/jsonl")
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name+"-"+ses.ID+".jsonl"))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(ses.JSONL)
		return
	}
	sum := sessionSummary(ses.SessionSummary)
	out := WorkerSession{
		Id: sum.Id, RuntimeAgent: sum.RuntimeAgent, Model: sum.Model, Endpoint: sum.Endpoint,
		Started: sum.Started, LastActivity: sum.LastActivity, Events: make([]SessionEvent, 0, len(ses.Events)),
	}
	for _, e := range ses.Events {
		out.Events = append(out.Events, sessionEvent(e))
	}
	writeJSON(w, http.StatusOK, out)
}

func sessionSummary(s runtime.SessionSummary) WorkerSessionSummary {
	return WorkerSessionSummary{
		Id: s.ID, RuntimeAgent: s.RuntimeAgent, Model: s.Model, Endpoint: s.Endpoint,
		Started: s.Started.UTC(), LastActivity: s.LastActivity.UTC(),
	}
}

func sessionEvent(e runtime.SessionEvent) SessionEvent {
	out := SessionEvent{Kind: SessionEventKind(e.Kind)}
	if !e.Time.IsZero() {
		out.Time = ptr(e.Time.UTC())
	}
	if e.Role != "" {
		out.Role = ptr(SessionEventRole(e.Role))
	}
	for _, f := range []struct {
		dst **string
		v   string
	}{{&out.Text, e.Text}, {&out.Tool, e.Tool}, {&out.CallId, e.CallID}, {&out.Data, e.Data}} {
		if f.v != "" {
			*f.dst = ptr(f.v)
		}
	}
	return out
}
