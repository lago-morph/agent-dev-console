package contracttest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
	"github.com/lago-morph/agent-dev-console/pkg/runtime"
)

// SessionReader is the contract suite of runtime.SessionReader (the Worker
// session viewer, docs/00-inputs.md owner request of 2026-12-15).
//
// newReader returns a reader whose runtime holds exactly the given sessions
// (their summaries and events; JSONL is the implementation's own). The
// sessions use the Worker "review" with the Runtime Agents review-alpha
// (Model alpha) and review-beta (Model beta) and the Endpoints e1 and e2;
// one session belongs to the Runtime Agent other-alpha of another Worker and
// one to the Endpoint e3, which the scope does not contain. Event times are
// whole milliseconds in UTC.
//
// Not covered: *errs.UnavailableError (the implementation's own tests).
func SessionReader(t *testing.T, newReader func(t *testing.T, sessions []runtime.Session) runtime.SessionReader) {
	ctx := context.Background()
	at := func(min int) time.Time { return time.Date(2026, 12, 15, 10, min, 0, 0, time.UTC) }
	session := func(id, agent, model, endpoint string, start, end int) runtime.Session {
		return runtime.Session{
			SessionSummary: runtime.SessionSummary{ID: id, RuntimeAgent: agent, Model: model, Endpoint: endpoint, Started: at(start), LastActivity: at(end)},
			Events: []runtime.SessionEvent{
				{Time: at(start), Kind: runtime.EventMessage, Role: runtime.RoleUser, Text: "hello from " + id},
				{Time: at(start), Kind: runtime.EventToolCall, Tool: "bash", CallID: "c1", Data: `{"command":"ls"}`},
				{Time: at(end), Kind: runtime.EventToolResult, Tool: "bash", CallID: "c1", Data: `{"result":"README.md"}`},
				{Time: at(end), Kind: runtime.EventMessage, Role: runtime.RoleAgent, Text: "**done** " + id},
			},
		}
	}
	const (
		s1 = "01a27bc8-0000-7000-8000-000000000001"
		s2 = "01a27bc8-0000-7000-8000-000000000002"
		s3 = "01a27bc8-0000-7000-8000-000000000003"
		sx = "01a27bc8-0000-7000-8000-0000000000aa" // another Worker's Runtime Agent
		se = "01a27bc8-0000-7000-8000-0000000000bb" // an Endpoint outside the scope
	)
	all := []runtime.Session{
		session(s1, "review-alpha", "alpha", "e1", 1, 5),
		session(s2, "review-beta", "beta", "e2", 2, 9),
		session(s3, "review-alpha", "alpha", "e2", 3, 7),
		session(sx, "other-alpha", "alpha", "e1", 4, 20),
		session(se, "review-alpha", "alpha", "e3", 4, 21),
	}
	scope := runtime.SessionScope{
		Worker:        "review",
		RuntimeAgents: []runtime.SessionAgent{{Name: "review-alpha", Model: "alpha"}, {Name: "review-beta", Model: "beta"}},
		Endpoints:     []string{"e1", "e2"},
	}

	t.Run("ListSessions returns the scope's sessions newest first", func(t *testing.T) {
		r := newReader(t, all)
		got, err := r.ListSessions(ctx, scope)
		if err != nil {
			t.Fatalf("ListSessions: %v", err)
		}
		want := []runtime.SessionSummary{all[1].SessionSummary, all[2].SessionSummary, all[0].SessionSummary}
		if len(got) != len(want) {
			t.Fatalf("ListSessions = %+v, want %+v", got, want)
		}
		for i := range want {
			if !summaryEqual(got[i], want[i]) {
				t.Errorf("session %d = %+v, want %+v", i, got[i], want[i])
			}
		}
	})

	t.Run("ListSessions of an empty scope is empty", func(t *testing.T) {
		r := newReader(t, all)
		for _, sc := range []runtime.SessionScope{
			{Worker: "review"},
			{Worker: "review", RuntimeAgents: scope.RuntimeAgents},
			{Worker: "review", Endpoints: scope.Endpoints},
		} {
			got, err := r.ListSessions(ctx, sc)
			if err != nil || len(got) != 0 {
				t.Errorf("ListSessions(%+v) = %+v, %v; want empty", sc, got, err)
			}
		}
	})

	t.Run("GetSession returns the transcript in time order and the JSONL", func(t *testing.T) {
		r := newReader(t, all)
		got, err := r.GetSession(ctx, scope, s3)
		if err != nil {
			t.Fatalf("GetSession: %v", err)
		}
		if !summaryEqual(got.SessionSummary, all[2].SessionSummary) {
			t.Errorf("summary = %+v, want %+v", got.SessionSummary, all[2].SessionSummary)
		}
		want := all[2].Events
		if len(got.Events) != len(want) {
			t.Fatalf("events = %+v, want %+v", got.Events, want)
		}
		for i := range want {
			g, w := got.Events[i], want[i]
			if !g.Time.Equal(w.Time) || g.Kind != w.Kind || g.Role != w.Role || g.Text != w.Text ||
				g.Tool != w.Tool || g.CallID != w.CallID || !jsonEqual(g.Data, w.Data) {
				t.Errorf("event %d = %+v, want %+v", i, g, w)
			}
		}
		lines := bytes.Split(bytes.TrimSuffix(got.JSONL, []byte("\n")), []byte("\n"))
		if len(got.JSONL) == 0 || len(lines) == 0 {
			t.Fatal("JSONL is empty")
		}
		for i, l := range lines {
			if !json.Valid(l) || !bytes.HasPrefix(bytes.TrimSpace(l), []byte("{")) {
				t.Errorf("JSONL line %d is not a JSON object: %q", i, l)
			}
		}
		if !bytes.Contains(got.JSONL, []byte("hello from "+s3)) {
			t.Error("JSONL does not hold the session's content")
		}
	})

	t.Run("GetSession outside the scope is NotFound", func(t *testing.T) {
		r := newReader(t, all)
		for _, id := range []string{sx, se, "01a27bc8-0000-7000-8000-0000000000ff"} {
			_, err := r.GetSession(ctx, scope, id)
			var nf *errs.NotFoundError
			if !errors.As(err, &nf) || nf.Ref.Kind != runtime.SessionKind || nf.Ref.Name != id {
				t.Errorf("GetSession(%s) error = %v, want *errs.NotFoundError{Session %s}", id, err, id)
			}
		}
	})
}

func summaryEqual(a, b runtime.SessionSummary) bool {
	return a.ID == b.ID && a.RuntimeAgent == b.RuntimeAgent && a.Model == b.Model && a.Endpoint == b.Endpoint &&
		a.Started.Equal(b.Started) && a.LastActivity.Equal(b.LastActivity)
}

// jsonEqual compares two JSON texts by value ("" equals "").
func jsonEqual(a, b string) bool {
	if a == "" || b == "" {
		return a == b
	}
	var x, y any
	if json.Unmarshal([]byte(a), &x) != nil || json.Unmarshal([]byte(b), &y) != nil {
		return a == b
	}
	xa, _ := json.Marshal(x)
	ya, _ := json.Marshal(y)
	return bytes.Equal(xa, ya)
}
