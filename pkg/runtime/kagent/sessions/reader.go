// Package sessions is the kagent runtime.SessionReader of the Worker session
// viewer (docs/00-inputs.md §29; docs/02 FR-242, FR-243). It reads kagent's
// sessions with the A2A 1.0 JSON-RPC method ListTasks on the controller's
// agent URL /agents/<runtime-ns>/<runtime-agent>, one task list per session
// (contextId), as each Endpoint principal: kagent keeps sessions private to
// (iss, sub) and Endpoint calls run as iss adc-inbound-proxy, sub
// endpoint:<e> (SP-05; decisions 3-5 of
// docs/owner-review/2026-12-14-orch/adc-f2v.4.md).
package sessions

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
	"github.com/lago-morph/agent-dev-console/pkg/inbound"
	"github.com/lago-morph/agent-dev-console/pkg/runtime"
	"github.com/lago-morph/agent-dev-console/pkg/runtime/generator"
)

// kagent's A2A metadata keys (kagent docs/architecture/a2a-metadata.md).
const (
	metaTimeline = "kagent.dev/a2a/timeline-position"
	metaCreated  = "kagent.dev/a2a/task-created-at"
	metaPartType = "kagent.dev/a2a/part-type"
	metaThought  = "kagent.dev/a2a/thought"
)

// pageSize is the ListTasks page size (kagent's maximum, 100).
const pageSize = 100

// Config configures a Reader.
type Config struct {
	// ControllerURL is the kagent controller's API base URL, e.g.
	// http://kagent-controller.kagent.svc.cluster.local:8083.
	ControllerURL string
	// RuntimeNamespace is namespaces.runtime, where the Runtime Agents are.
	RuntimeNamespace string
	// HTTPClient calls the controller; nil is a client with a 30 s timeout.
	HTTPClient *http.Client
	// Now returns the current time (the JWT's iat and exp); nil is time.Now.
	Now func() time.Time
}

// Reader is the kagent runtime.SessionReader.
type Reader struct {
	base, ns string
	client   *http.Client
	identity inbound.JWTForwarder
}

var _ runtime.SessionReader = (*Reader)(nil)

// New returns a Reader. It signs its identity JWTs with a random key made
// here: kagent does not verify the signature (SP-05), so no real secret is
// used (decision 4).
func New(cfg Config) (*Reader, error) {
	if cfg.ControllerURL == "" || cfg.RuntimeNamespace == "" {
		return nil, errors.New("sessions: ControllerURL and RuntimeNamespace are required")
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	return &Reader{
		base: strings.TrimSuffix(cfg.ControllerURL, "/"), ns: cfg.RuntimeNamespace, client: client,
		identity: inbound.JWTForwarder{
			SubjectPrefix: generator.IdentitySubjectPrefix, Now: cfg.Now,
			Key: func() ([]byte, error) { return key, nil },
		},
	}, nil
}

// ListSessions implements runtime.SessionReader.
func (r *Reader) ListSessions(ctx context.Context, scope runtime.SessionScope) ([]runtime.SessionSummary, error) {
	out := []runtime.SessionSummary{}
	for _, a := range scope.RuntimeAgents {
		for _, e := range scope.Endpoints {
			tasks, err := r.listTasks(ctx, a.Name, e, "")
			if errors.Is(err, errNotVisible) {
				continue
			}
			if err != nil {
				return nil, err
			}
			byContext := map[string][]*task{}
			var order []string
			for _, t := range tasks {
				if _, ok := byContext[t.ContextID]; !ok {
					order = append(order, t.ContextID)
				}
				byContext[t.ContextID] = append(byContext[t.ContextID], t)
			}
			for _, id := range order {
				out = append(out, summary(id, a, e, byContext[id]))
			}
		}
	}
	slices.SortFunc(out, func(a, b runtime.SessionSummary) int {
		if c := b.LastActivity.Compare(a.LastActivity); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return out, nil
}

// GetSession implements runtime.SessionReader.
func (r *Reader) GetSession(ctx context.Context, scope runtime.SessionScope, id string) (*runtime.Session, error) {
	if id != "" {
		for _, a := range scope.RuntimeAgents {
			for _, e := range scope.Endpoints {
				tasks, err := r.listTasks(ctx, a.Name, e, id)
				if errors.Is(err, errNotVisible) || (err == nil && len(tasks) == 0) {
					continue
				}
				if err != nil {
					return nil, err
				}
				sortTasks(tasks)
				s := &runtime.Session{SessionSummary: summary(id, a, e, tasks), Events: events(tasks)}
				for _, t := range tasks {
					var line bytes.Buffer
					if err := json.Compact(&line, t.raw); err != nil {
						return nil, err
					}
					s.JSONL = append(append(s.JSONL, line.Bytes()...), '\n')
				}
				return s, nil
			}
		}
	}
	return nil, &errs.NotFoundError{Ref: core.ObjectRef{Kind: runtime.SessionKind, Name: id}}
}

// errNotVisible: kagent answered, but this (agent, principal) has no such
// session or agent (a JSON-RPC error, HTTP 404).
var errNotVisible = errors.New("sessions: not visible to this principal")

func unavailable() error { return &errs.UnavailableError{Dependency: errs.DependencyRuntime} }

// listTasks reads every task of agent visible to endpoint's principal,
// following the pages; contextID "" lists all its sessions.
func (r *Reader) listTasks(ctx context.Context, agent, endpoint, contextID string) ([]*task, error) {
	var out []*task
	seen := map[string]bool{}
	token := ""
	for {
		params := map[string]any{"includeArtifacts": true, "pageSize": pageSize}
		if token != "" {
			params["pageToken"] = token
		}
		if contextID != "" {
			params["contextId"] = contextID
		}
		page, err := r.call(ctx, agent, endpoint, params)
		if err != nil {
			return nil, err
		}
		out = append(out, page.Tasks...)
		if page.NextPageToken == "" {
			return out, nil
		}
		if seen[page.NextPageToken] {
			return nil, fmt.Errorf("sessions: kagent repeated the page token of %s: %w", agent, unavailable())
		}
		seen[page.NextPageToken] = true
		token = page.NextPageToken
	}
}

type listTasksResult struct {
	Tasks         []*task `json:"tasks"`
	NextPageToken string  `json:"nextPageToken"`
}

func (r *Reader) call(ctx context.Context, agent, endpoint string, params map[string]any) (*listTasksResult, error) {
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "ListTasks", "params": params})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.base+"/agents/"+r.ns+"/"+agent, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("A2A-Version", "1.0")
	if err := r.identity.Forward(req, endpoint); err != nil {
		return nil, err
	}
	resp, err := r.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("sessions: ListTasks %s: %v: %w", agent, err, unavailable())
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(resp.Body)
	switch {
	case err != nil:
		return nil, fmt.Errorf("sessions: ListTasks %s: %v: %w", agent, err, unavailable())
	case resp.StatusCode == http.StatusNotFound:
		return nil, errNotVisible
	case resp.StatusCode != http.StatusOK:
		// 401 included: kagent refused the identity JWT.
		return nil, fmt.Errorf("sessions: ListTasks %s: HTTP %d: %w", agent, resp.StatusCode, unavailable())
	}
	var rpc struct {
		Result *listTasksResult `json:"result"`
		Error  *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(raw, &rpc); err != nil {
		return nil, fmt.Errorf("sessions: ListTasks %s: %v: %w", agent, err, unavailable())
	}
	if rpc.Error != nil {
		return nil, errNotVisible
	}
	if rpc.Result == nil {
		return &listTasksResult{}, nil
	}
	return rpc.Result, nil
}

// task is the part of an A2A 1.0 Task the reader uses, with its raw JSON.
type task struct {
	ID        string `json:"id"`
	ContextID string `json:"contextId"`
	Status    struct {
		State     string   `json:"state"`
		Message   *message `json:"message"`
		Timestamp string   `json:"timestamp"`
	} `json:"status"`
	History   []message                  `json:"history"`
	Artifacts []artifact                 `json:"artifacts"`
	Metadata  map[string]json.RawMessage `json:"metadata"`
	raw       json.RawMessage
}

func (t *task) UnmarshalJSON(b []byte) error {
	type plain task
	if err := json.Unmarshal(b, (*plain)(t)); err != nil {
		return err
	}
	t.raw = slices.Clone(b)
	return nil
}

type message struct {
	MessageID string                     `json:"messageId"`
	Role      string                     `json:"role"`
	Parts     []part                     `json:"parts"`
	Metadata  map[string]json.RawMessage `json:"metadata"`
}

type artifact struct {
	Parts    []part                     `json:"parts"`
	Metadata map[string]json.RawMessage `json:"metadata"`
}

type part struct {
	Text     *string                    `json:"text"`
	Data     json.RawMessage            `json:"data"`
	Filename string                     `json:"filename"`
	Metadata map[string]json.RawMessage `json:"metadata"`
}

func metaString(m map[string]json.RawMessage, key string) string {
	var s string
	if v, ok := m[key]; ok && json.Unmarshal(v, &s) == nil {
		return s
	}
	return ""
}

func metaTime(m map[string]json.RawMessage, key string) time.Time {
	t, _ := time.Parse(time.RFC3339Nano, metaString(m, key))
	return t
}

func (t *task) created() time.Time { return metaTime(t.Metadata, metaCreated) }

func sortTasks(tasks []*task) {
	slices.SortStableFunc(tasks, func(a, b *task) int {
		if c := a.created().Compare(b.created()); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
}

// summary: Started is the earliest task creation (else the earliest
// timeline position), LastActivity the latest status or timeline time.
func summary(id string, a runtime.SessionAgent, endpoint string, tasks []*task) runtime.SessionSummary {
	s := runtime.SessionSummary{ID: id, RuntimeAgent: a.Name, Model: a.Model, Endpoint: endpoint}
	var first time.Time
	seen := func(t time.Time) {
		if t.IsZero() {
			return
		}
		if first.IsZero() || t.Before(first) {
			first = t
		}
		if t.After(s.LastActivity) {
			s.LastActivity = t
		}
	}
	for _, t := range tasks {
		if c := t.created(); !c.IsZero() && (s.Started.IsZero() || c.Before(s.Started)) {
			s.Started = c
		}
		ts, _ := time.Parse(time.RFC3339Nano, t.Status.Timestamp)
		seen(ts)
		for _, m := range t.History {
			seen(metaTime(m.Metadata, metaTimeline))
		}
		for _, ar := range t.Artifacts {
			seen(metaTime(ar.Metadata, metaTimeline))
		}
		if t.Status.Message != nil {
			seen(metaTime(t.Status.Message.Metadata, metaTimeline))
		}
	}
	if s.Started.IsZero() {
		s.Started = first
	}
	if s.LastActivity.Before(s.Started) {
		s.LastActivity = s.Started
	}
	return s
}

// failed are the terminal states shown as a status entry.
var failed = map[string]string{
	"TASK_STATE_FAILED": "failed", "TASK_STATE_REJECTED": "rejected", "TASK_STATE_CANCELED": "canceled",
}

// events builds the transcript: per task its history, artifacts and status
// message, ordered by timeline position (an item without one keeps its
// place after the previous item).
func events(tasks []*task) []runtime.SessionEvent {
	type item struct {
		at     time.Time
		events []runtime.SessionEvent
	}
	var items []item
	var last time.Time
	add := func(at time.Time, evs []runtime.SessionEvent) {
		if at.IsZero() {
			at = last
		}
		last = at
		for i := range evs {
			evs[i].Time = at
		}
		items = append(items, item{at, evs})
	}
	for _, t := range tasks {
		if c := t.created(); last.IsZero() {
			last = c
		}
		ids := map[string]bool{}
		for _, m := range t.History {
			ids[m.MessageID] = true
			add(metaTime(m.Metadata, metaTimeline), partEvents(m.Parts, role(m.Role)))
		}
		for _, a := range t.Artifacts {
			add(metaTime(a.Metadata, metaTimeline), partEvents(a.Parts, runtime.RoleAgent))
		}
		ts, _ := time.Parse(time.RFC3339Nano, t.Status.Timestamp)
		if m := t.Status.Message; m != nil && !ids[m.MessageID] {
			at := metaTime(m.Metadata, metaTimeline)
			if at.IsZero() {
				at = ts
			}
			add(at, partEvents(m.Parts, role(m.Role)))
		}
		if state, ok := failed[t.Status.State]; ok {
			add(ts, []runtime.SessionEvent{{Kind: runtime.EventStatus, Text: state}})
		}
	}
	slices.SortStableFunc(items, func(a, b item) int { return a.at.Compare(b.at) })
	out := []runtime.SessionEvent{}
	for _, it := range items {
		out = append(out, it.events...)
	}
	return out
}

func role(r string) string {
	if r == "ROLE_USER" {
		return runtime.RoleUser
	}
	return runtime.RoleAgent
}

func partEvents(parts []part, role string) []runtime.SessionEvent {
	var out []runtime.SessionEvent
	for _, p := range parts {
		switch {
		case p.Text != nil:
			kind := runtime.EventMessage
			if v, ok := p.Metadata[metaThought]; ok && string(v) == "true" {
				kind = runtime.EventThought
			}
			out = append(out, runtime.SessionEvent{Kind: kind, Role: role, Text: *p.Text})
		case p.Data != nil:
			switch metaString(p.Metadata, metaPartType) {
			case "function_call":
				var c struct {
					ID   string          `json:"id"`
					Name string          `json:"name"`
					Args json.RawMessage `json:"args"`
				}
				_ = json.Unmarshal(p.Data, &c)
				out = append(out, runtime.SessionEvent{Kind: runtime.EventToolCall, Tool: c.Name, CallID: c.ID, Data: string(c.Args)})
			case "function_response":
				var c struct {
					ID       string          `json:"id"`
					Name     string          `json:"name"`
					Response json.RawMessage `json:"response"`
				}
				_ = json.Unmarshal(p.Data, &c)
				out = append(out, runtime.SessionEvent{Kind: runtime.EventToolResult, Tool: c.Name, CallID: c.ID, Data: string(c.Response)})
			default:
				out = append(out, runtime.SessionEvent{Kind: runtime.EventMessage, Role: role, Text: "```json\n" + string(p.Data) + "\n```"})
			}
		default:
			name := p.Filename
			if name == "" {
				name = "unnamed"
			}
			out = append(out, runtime.SessionEvent{Kind: runtime.EventMessage, Role: role, Text: "[file: " + name + "]"})
		}
	}
	return out
}
