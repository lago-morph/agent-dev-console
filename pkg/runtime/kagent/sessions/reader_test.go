package sessions

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lago-morph/agent-dev-console/pkg/contracttest"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
	"github.com/lago-morph/agent-dev-console/pkg/runtime"
)

const ns = "adc-runtime"

// fakeController serves A2A ListTasks like kagent's controller: per agent
// path and JWT sub, one task per page.
type fakeController struct {
	t        *testing.T
	sessions []runtime.Session
	mu       sync.Mutex
	headers  []http.Header
	status   int // != 0: answer every request with this status
	repeat   bool
}

func (f *fakeController) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.headers = append(f.headers, r.Header.Clone())
	f.mu.Unlock()
	if f.status != 0 {
		w.WriteHeader(f.status)
		return
	}
	agent, ok := strings.CutPrefix(r.URL.Path, "/agents/"+ns+"/")
	if !ok || r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	sub := subject(f.t, r.Header.Get("Authorization"))
	var req struct {
		Method string `json:"method"`
		Params struct {
			ContextID        string `json:"contextId"`
			PageToken        string `json:"pageToken"`
			IncludeArtifacts bool   `json:"includeArtifacts"`
		} `json:"params"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Method != "ListTasks" || !req.Params.IncludeArtifacts {
		f.t.Errorf("unexpected request %+v (%v)", req, err)
	}
	var tasks []any
	for _, s := range f.sessions {
		if s.RuntimeAgent != agent || "endpoint:"+s.Endpoint != sub {
			continue
		}
		if req.Params.ContextID == "" || req.Params.ContextID == s.ID {
			tasks = append(tasks, taskJSON(s))
		}
	}
	if req.Params.ContextID != "" && len(tasks) == 0 {
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": 1, "error": map[string]any{"code": -31403, "message": "context does not belong to this Agent"}})
		return
	}
	i, _ := strconv.Atoi(req.Params.PageToken)
	result := map[string]any{"tasks": []any{}}
	if i < len(tasks) {
		result["tasks"] = tasks[i : i+1]
		if i+1 < len(tasks) {
			result["nextPageToken"] = strconv.Itoa(i + 1)
		}
	}
	if f.repeat {
		result["nextPageToken"] = "0"
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": 1, "result": result})
}

func subject(t *testing.T, auth string) string {
	parts := strings.Split(strings.TrimPrefix(auth, "Bearer "), ".")
	if len(parts) != 3 {
		t.Errorf("Authorization %q is not a bearer JWT", auth)
		return ""
	}
	b, _ := base64.RawURLEncoding.DecodeString(parts[1])
	var c struct{ Sub string }
	_ = json.Unmarshal(b, &c)
	return c.Sub
}

// taskJSON is one A2A task holding a seeded session: user messages in the
// history, everything else as artifacts, every item at its event time.
func taskJSON(s runtime.Session) map[string]any {
	ts := func(t time.Time) string { return t.Format(time.RFC3339Nano) }
	var history, artifacts []any
	for i, e := range s.Events {
		md := map[string]any{metaTimeline: ts(e.Time)}
		var p map[string]any
		switch e.Kind {
		case runtime.EventToolCall:
			p = map[string]any{"data": map[string]any{"id": e.CallID, "name": e.Tool, "args": json.RawMessage(e.Data)}, "metadata": map[string]any{metaPartType: "function_call"}}
		case runtime.EventToolResult:
			p = map[string]any{"data": map[string]any{"id": e.CallID, "name": e.Tool, "response": json.RawMessage(e.Data)}, "metadata": map[string]any{metaPartType: "function_response"}}
		default:
			p = map[string]any{"text": e.Text}
		}
		if e.Kind == runtime.EventMessage && e.Role == runtime.RoleUser {
			history = append(history, map[string]any{"messageId": "m" + strconv.Itoa(i), "role": "ROLE_USER", "parts": []any{p}, "metadata": md})
		} else {
			artifacts = append(artifacts, map[string]any{"artifactId": "a" + strconv.Itoa(i), "parts": []any{p}, "metadata": md})
		}
	}
	return map[string]any{
		"id": "t-" + s.ID, "contextId": s.ID, "history": history, "artifacts": artifacts,
		"status":   map[string]any{"state": "TASK_STATE_COMPLETED", "timestamp": ts(s.LastActivity)},
		"metadata": map[string]any{metaCreated: ts(s.Started)},
	}
}

func newReader(t *testing.T, f *fakeController) *Reader {
	t.Helper()
	f.t = t
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	r, err := New(Config{ControllerURL: srv.URL + "/", RuntimeNamespace: ns})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestContract(t *testing.T) {
	contracttest.SessionReader(t, func(t *testing.T, sessions []runtime.Session) runtime.SessionReader {
		return newReader(t, &fakeController{sessions: sessions})
	})
}

var scope = runtime.SessionScope{Worker: "w", RuntimeAgents: []runtime.SessionAgent{{Name: "w-m", Model: "m"}}, Endpoints: []string{"e1"}}

func TestIdentityJWT(t *testing.T) {
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	f := &fakeController{}
	r := newReader(t, f)
	r.identity.Now = func() time.Time { return now }
	if _, err := r.ListSessions(context.Background(), scope); err != nil {
		t.Fatal(err)
	}
	h := f.headers[0]
	if got := h.Values("Authorization"); len(got) != 1 {
		t.Fatalf("Authorization headers = %d, want 1", len(got))
	}
	if h.Get("A2A-Version") != "1.0" || h.Get("Content-Type") != "application/json" {
		t.Errorf("headers = %v", h)
	}
	parts := strings.Split(strings.TrimPrefix(h.Get("Authorization"), "Bearer "), ".")
	b, _ := base64.RawURLEncoding.DecodeString(parts[1])
	var c struct {
		Iss, Sub string
		Exp, Iat int64
	}
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	if c.Iss != "adc-inbound-proxy" || c.Sub != "endpoint:e1" || c.Iat != now.Unix() || c.Exp != now.Add(5*time.Minute).Unix() {
		t.Errorf("claims = %+v", c)
	}
}

func TestUnavailable(t *testing.T) {
	for _, status := range []int{http.StatusServiceUnavailable, http.StatusUnauthorized} {
		r := newReader(t, &fakeController{status: status})
		_, err := r.ListSessions(context.Background(), scope)
		var u *errs.UnavailableError
		if !errors.As(err, &u) || u.Dependency != errs.DependencyRuntime {
			t.Errorf("HTTP %d: ListSessions error = %v, want UnavailableError{runtime}", status, err)
		}
		if _, err := r.GetSession(context.Background(), scope, "x"); !errors.As(err, &u) {
			t.Errorf("HTTP %d: GetSession error = %v, want UnavailableError", status, err)
		}
	}
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()
	r, _ := New(Config{ControllerURL: srv.URL, RuntimeNamespace: ns})
	var u *errs.UnavailableError
	if _, err := r.ListSessions(context.Background(), scope); !errors.As(err, &u) {
		t.Errorf("closed server: error = %v, want UnavailableError", err)
	}
}

func TestRepeatedPageToken(t *testing.T) {
	s := runtime.Session{SessionSummary: runtime.SessionSummary{ID: "s1", RuntimeAgent: "w-m", Endpoint: "e1"}}
	r := newReader(t, &fakeController{sessions: []runtime.Session{s}, repeat: true})
	if _, err := r.ListSessions(context.Background(), scope); err == nil || !strings.Contains(err.Error(), "repeated the page token") {
		t.Errorf("error = %v, want repeated page token", err)
	}
}

// TestKagentFixture maps a trimmed real ListTasks answer of kagent
// v1.1.0-beta1 (testdata/listtasks.json).
func TestKagentFixture(t *testing.T) {
	body, err := os.ReadFile("testdata/listtasks.json")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(body) }))
	t.Cleanup(srv.Close)
	r, _ := New(Config{ControllerURL: srv.URL, RuntimeNamespace: ns})
	const id = "01a27bc8-839c-7de8-847f-fa4b372ef51f"
	list, err := r.ListSessions(context.Background(), scope)
	if err != nil || len(list) != 1 {
		t.Fatalf("ListSessions = %+v, %v", list, err)
	}
	want := runtime.SessionSummary{ID: id, RuntimeAgent: "w-m", Model: "m", Endpoint: "e1",
		Started:      time.Date(2026, 12, 15, 22, 17, 50, 300547000, time.UTC),
		LastActivity: time.Date(2026, 12, 15, 22, 18, 3, 113000000, time.UTC)}
	if g := list[0]; g.ID != want.ID || !g.Started.Equal(want.Started) || !g.LastActivity.Equal(want.LastActivity) || g.Endpoint != "e1" || g.Model != "m" {
		t.Errorf("summary = %+v, want %+v", g, want)
	}
	s, err := r.GetSession(context.Background(), scope, id)
	if err != nil {
		t.Fatal(err)
	}
	kinds := []runtime.SessionEventKind{}
	for _, e := range s.Events {
		kinds = append(kinds, e.Kind)
	}
	wantKinds := []runtime.SessionEventKind{runtime.EventMessage, runtime.EventToolCall, runtime.EventToolResult, runtime.EventMessage}
	if len(kinds) != len(wantKinds) {
		t.Fatalf("kinds = %v, want %v", kinds, wantKinds)
	}
	for i := range wantKinds {
		if kinds[i] != wantKinds[i] {
			t.Fatalf("kinds = %v, want %v", kinds, wantKinds)
		}
	}
	e := s.Events
	if e[0].Role != runtime.RoleUser || !strings.Contains(e[0].Text, "probe from orchestrator") ||
		!e[0].Time.Equal(time.Date(2026, 12, 15, 22, 17, 48, 604744465, time.UTC)) {
		t.Errorf("user message = %+v", e[0])
	}
	if e[1].Tool != "bash" || e[1].CallID != "toolu_01NHyhxWt53Xy2fu6nvXSiz7" || !strings.Contains(e[1].Data, `"command"`) {
		t.Errorf("tool call = %+v", e[1])
	}
	if e[2].Tool != "bash" || e[2].CallID != e[1].CallID || !strings.Contains(e[2].Data, `"result"`) {
		t.Errorf("tool result = %+v", e[2])
	}
	if e[3].Role != runtime.RoleAgent || !strings.HasPrefix(e[3].Text, "**Summary") {
		t.Errorf("agent message = %+v", e[3])
	}
	if lines := strings.Count(string(s.JSONL), "\n"); lines != 1 || !json.Valid([]byte(strings.TrimSpace(string(s.JSONL)))) {
		t.Errorf("JSONL has %d lines or is invalid", lines)
	}
}

func TestFailedTask(t *testing.T) {
	body := `{"jsonrpc":"2.0","id":1,"result":{"tasks":[{"id":"t1","contextId":"c1",
	"history":[{"messageId":"m1","role":"ROLE_USER","parts":[{"text":"go"}],"metadata":{"kagent.dev/a2a/timeline-position":"2026-12-12T04:27:21Z"}}],
	"metadata":{"kagent.dev/a2a/task-created-at":"2026-12-12T04:27:21Z"},
	"status":{"state":"TASK_STATE_FAILED","timestamp":"2026-12-12T04:27:23Z","message":{"messageId":"m2","role":"ROLE_AGENT","parts":[{"text":"llm error"},{"text":"hmm","metadata":{"kagent.dev/a2a/thought":true}}]}}}]}}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) }))
	t.Cleanup(srv.Close)
	r, _ := New(Config{ControllerURL: srv.URL, RuntimeNamespace: ns})
	s, err := r.GetSession(context.Background(), scope, "c1")
	if err != nil {
		t.Fatal(err)
	}
	got := []string{}
	for _, e := range s.Events {
		got = append(got, string(e.Kind)+":"+e.Role+":"+e.Text)
	}
	want := "message:user:go|message:agent:llm error|thought:agent:hmm|status::failed"
	if strings.Join(got, "|") != want {
		t.Errorf("events = %v, want %s", got, want)
	}
}
