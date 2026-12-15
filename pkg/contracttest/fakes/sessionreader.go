package fakes

import (
	"context"
	"encoding/json"
	"slices"
	"sync"

	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
	"github.com/lago-morph/agent-dev-console/pkg/runtime"
)

// SessionReader is a fake runtime.SessionReader over sessions held in memory.
// A session is visible in a scope when its RuntimeAgent and Endpoint are in
// the scope. Its JSONL is one line per event: the event as JSON. Err, when
// set, is returned by every call.
type SessionReader struct {
	mu       sync.Mutex
	sessions []runtime.Session
	Err      error
}

var _ runtime.SessionReader = (*SessionReader)(nil)

// NewSessionReader returns a fake holding the given sessions.
func NewSessionReader(sessions ...runtime.Session) *SessionReader {
	r := &SessionReader{}
	r.Add(sessions...)
	return r
}

// Add stores sessions; a session with JSONL nil gets one line per event.
func (r *SessionReader) Add(sessions ...runtime.Session) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, s := range sessions {
		if s.JSONL == nil {
			for _, e := range s.Events {
				line, err := json.Marshal(e)
				if err != nil {
					panic(err) // strings and times always marshal
				}
				s.JSONL = append(append(s.JSONL, line...), '\n')
			}
		}
		r.sessions = append(r.sessions, s)
	}
}

func inScope(scope runtime.SessionScope, s runtime.SessionSummary) bool {
	return slices.ContainsFunc(scope.RuntimeAgents, func(a runtime.SessionAgent) bool { return a.Name == s.RuntimeAgent }) &&
		slices.Contains(scope.Endpoints, s.Endpoint)
}

// ListSessions implements runtime.SessionReader.
func (r *SessionReader) ListSessions(_ context.Context, scope runtime.SessionScope) ([]runtime.SessionSummary, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Err != nil {
		return nil, r.Err
	}
	out := []runtime.SessionSummary{}
	for _, s := range r.sessions {
		if inScope(scope, s.SessionSummary) {
			out = append(out, s.SessionSummary)
		}
	}
	slices.SortFunc(out, func(a, b runtime.SessionSummary) int {
		if c := b.LastActivity.Compare(a.LastActivity); c != 0 {
			return c
		}
		return compareStrings(a.ID, b.ID)
	})
	return out, nil
}

// GetSession implements runtime.SessionReader.
func (r *SessionReader) GetSession(_ context.Context, scope runtime.SessionScope, id string) (*runtime.Session, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Err != nil {
		return nil, r.Err
	}
	for _, s := range r.sessions {
		if s.ID == id && inScope(scope, s.SessionSummary) {
			c := s
			c.Events = slices.Clone(s.Events)
			c.JSONL = slices.Clone(s.JSONL)
			return &c, nil
		}
	}
	return nil, &errs.NotFoundError{Ref: core.ObjectRef{Kind: runtime.SessionKind, Name: id}}
}

func compareStrings(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}
