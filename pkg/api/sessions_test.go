package api

import (
	"strings"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3filter"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
	"github.com/lago-morph/agent-dev-console/pkg/runtime"
)

func init() {
	// The JSONL download is a string body to the response validation.
	openapi3filter.RegisterBodyDecoder("application/jsonl", openapi3filter.PlainBodyDecoder)
}

const idLockedWorker = "11111111-1111-4111-8111-000000000010"

// sessionFixtures seeds the baseline plus Worker locked (adminEdit set,
// Model alpha) and the fake runtime's sessions: two of review (one through
// ep-off, to which review is not subscribed), one of locked and one of a
// Runtime Agent outside the tree.
func sessionFixtures(t *testing.T, h *harness) {
	t.Helper()
	h.seed(append(baseline(), rec(core.KindWorker, idLockedWorker, "locked", &v1alpha1.WorkerSpec{
		CommonSpec: v1alpha1.CommonSpec{Permissions: perms(true, false)},
		ModelRefs:  []v1alpha1.WorkerRef{wref(idModel, false)},
	}))...)
	at := func(m int) time.Time { return time.Date(2026, 12, 15, 10, m, 0, 0, time.UTC) }
	h.sessions.Add(
		runtime.Session{SessionSummary: runtime.SessionSummary{ID: "s-old", RuntimeAgent: "review-alpha", Model: "alpha", Endpoint: "ep-off", Started: at(0), LastActivity: at(1)},
			Events: []runtime.SessionEvent{{Time: at(0), Kind: runtime.EventMessage, Role: runtime.RoleUser, Text: "hi"}}},
		runtime.Session{SessionSummary: runtime.SessionSummary{ID: "s-new", RuntimeAgent: "review-alpha", Model: "alpha", Endpoint: "ep-bearer", Started: at(2), LastActivity: at(5)},
			Events: []runtime.SessionEvent{
				{Time: at(2), Kind: runtime.EventMessage, Role: runtime.RoleUser, Text: "Review PR 7"},
				{Time: at(3), Kind: runtime.EventToolCall, Tool: "get_pr", CallID: "c1", Data: `{"n":7}`},
				{Kind: runtime.EventToolResult, Tool: "get_pr", CallID: "c1", Data: `{"ok":true}`},
				{Time: at(5), Kind: runtime.EventMessage, Role: runtime.RoleAgent, Text: "**LGTM**"},
			}},
		runtime.Session{SessionSummary: runtime.SessionSummary{ID: "s-locked", RuntimeAgent: "locked-alpha", Model: "alpha", Endpoint: "ep-bearer", Started: at(3), LastActivity: at(4)}},
		runtime.Session{SessionSummary: runtime.SessionSummary{ID: "s-other", RuntimeAgent: "gone-alpha", Model: "alpha", Endpoint: "ep-bearer", Started: at(6), LastActivity: at(7)}},
	)
}

// TestListWorkerSessions is FR-242: anyone who may view the Worker gets its
// sessions' metadata, newest first, also for a Worker with adminEdit set,
// including sessions through an Endpoint it no longer subscribes to.
func TestListWorkerSessions(t *testing.T) {
	h := newHarness(t, realPolicy)
	sessionFixtures(t, h)
	for _, who := range []map[string]string{asAlice, asBob, actAs(asBob, "user")} {
		r := h.do("GET", "/api/v1/workers/review/sessions", nil, who)
		expect(t, r, 200, "")
		if r.Header.Get("X-ADC-Commit") == "" {
			t.Error("no X-ADC-Commit")
		}
		var l WorkerSessionList
		r.decode(t, &l)
		if l.Worker != "review" || len(l.Items) != 2 || l.Items[0].Id != "s-new" || l.Items[1].Id != "s-old" ||
			l.Items[0].RuntimeAgent != "review-alpha" || l.Items[0].Model != "alpha" || l.Items[0].Endpoint != "ep-bearer" {
			t.Errorf("list %s", r.body)
		}
		if strings.Contains(string(r.body), "Review PR") || strings.Contains(string(r.body), "events") {
			t.Errorf("list carries conversation content: %s", r.body)
		}
		var locked WorkerSessionList
		h.do("GET", "/api/v1/workers/locked/sessions", nil, who).decode(t, &locked)
		if len(locked.Items) != 1 || locked.Items[0].Id != "s-locked" {
			t.Errorf("locked list %+v", locked)
		}
	}
	expect(t, h.do("GET", "/api/v1/workers/review/sessions", nil, anon), 401, codeUnauthenticated)
	expect(t, h.do("GET", "/api/v1/workers/nobody/sessions", nil, asAlice), 404, codeNotFound)

	h.sessions.Err = &errs.UnavailableError{Dependency: errs.DependencyRuntime}
	expect(t, h.do("GET", "/api/v1/workers/review/sessions", nil, asAlice), 503, codeInternal)
}

// TestListWorkerSessionsEmpty: no sessions is an empty list.
func TestListWorkerSessionsEmpty(t *testing.T) {
	h := newHarness(t, realPolicy)
	h.seed(baseline()...)
	r := h.do("GET", "/api/v1/workers/review/sessions", nil, asAlice)
	expect(t, r, 200, "")
	if !strings.Contains(string(r.body), `"items":[]`) {
		t.Errorf("body %s", r.body)
	}
}

// TestGetWorkerSession is FR-243: the transcript and the JSONL only for a
// caller who may edit the Worker (admin, or user when adminEdit is not
// set); an admin acting as user is decided as a user (FR-241).
func TestGetWorkerSession(t *testing.T) {
	h := newHarness(t, realPolicy)
	sessionFixtures(t, h)
	for _, c := range []struct {
		name, path string
		who        map[string]string
		status     int
	}{
		{"user, editable", "/api/v1/workers/review/sessions/s-new", asAlice, 200},
		{"admin, editable", "/api/v1/workers/review/sessions/s-new", asBob, 200},
		{"acting admin, editable", "/api/v1/workers/review/sessions/s-new", actAs(asBob, "user"), 200},
		{"user, adminEdit", "/api/v1/workers/locked/sessions/s-locked", asAlice, 403},
		{"admin, adminEdit", "/api/v1/workers/locked/sessions/s-locked", asBob, 200},
		{"acting admin, adminEdit", "/api/v1/workers/locked/sessions/s-locked", actAs(asBob, "user"), 403},
	} {
		for _, format := range []string{"", "?format=json", "?format=jsonl"} {
			r := h.do("GET", c.path+format, nil, c.who)
			if r.StatusCode != c.status {
				t.Errorf("%s %s: status %d, want %d: %s", c.name, format, r.StatusCode, c.status, r.body)
				continue
			}
			if c.status == 403 {
				p := r.problem(t)
				if p.Code != codeForbidden || p.Violations == nil || len(*p.Violations) != 1 || (*p.Violations)[0].Reason != "adminEdit" {
					t.Errorf("%s: %s", c.name, r.body)
				}
				if strings.Contains(string(r.body), "s-locked\"") && strings.Contains(string(r.body), "events") {
					t.Errorf("%s: content leaked: %s", c.name, r.body)
				}
			}
		}
	}

	r := h.do("GET", "/api/v1/workers/review/sessions/s-new", nil, asAlice)
	var s WorkerSession
	r.decode(t, &s)
	if s.Id != "s-new" || s.RuntimeAgent != "review-alpha" || s.Endpoint != "ep-bearer" || len(s.Events) != 4 {
		t.Fatalf("session %s", r.body)
	}
	if e := s.Events[1]; e.Kind != ToolCall || *e.Tool != "get_pr" || *e.CallId != "c1" || *e.Data != `{"n":7}` || e.Role != nil || e.Time == nil {
		t.Errorf("tool call %s", r.body)
	}
	if e := s.Events[2]; e.Time != nil || e.Kind != ToolResult {
		t.Errorf("tool result without time %s", r.body)
	}
	if e := s.Events[3]; *e.Role != SessionEventRoleAgent || *e.Text != "**LGTM**" {
		t.Errorf("agent message %s", r.body)
	}

	r = h.do("GET", "/api/v1/workers/review/sessions/s-new?format=jsonl", nil, asAlice)
	if ct := r.Header.Get("Content-Type"); ct != "application/jsonl" {
		t.Errorf("Content-Type %q", ct)
	}
	if cd := r.Header.Get("Content-Disposition"); cd != `attachment; filename="review-s-new.jsonl"` {
		t.Errorf("Content-Disposition %q", cd)
	}
	if lines := strings.Split(strings.TrimSuffix(string(r.body), "\n"), "\n"); len(lines) != 4 || !strings.Contains(lines[0], "Review PR 7") {
		t.Errorf("jsonl %s", r.body)
	}

	// Another Worker's session, an unknown session or Worker: 404; a bad
	// format: 422; the runtime down: 503.
	expect(t, h.do("GET", "/api/v1/workers/review/sessions/s-locked", nil, asAlice), 404, codeNotFound)
	expect(t, h.do("GET", "/api/v1/workers/review/sessions/s-other", nil, asBob), 404, codeNotFound)
	expect(t, h.do("GET", "/api/v1/workers/review/sessions/nope", nil, asAlice), 404, codeNotFound)
	expect(t, h.do("GET", "/api/v1/workers/nobody/sessions/s-new", nil, asBob), 404, codeNotFound)
	expect(t, h.do("GET", "/api/v1/workers/review/sessions/s-new?format=xml", nil, asAlice), 422, codeValidation)
	expect(t, h.do("GET", "/api/v1/workers/review/sessions/s-new", nil, anon), 401, codeUnauthenticated)
	h.sessions.Err = &errs.UnavailableError{Dependency: errs.DependencyRuntime}
	expect(t, h.do("GET", "/api/v1/workers/review/sessions/s-new", nil, asAlice), 503, codeInternal)
	// The decision comes before the runtime is asked.
	expect(t, h.do("GET", "/api/v1/workers/locked/sessions/s-locked", nil, asAlice), 403, codeForbidden)
}
