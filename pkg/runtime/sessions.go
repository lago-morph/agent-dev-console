package runtime

import (
	"context"
	"time"

	"github.com/lago-morph/agent-dev-console/pkg/core"
)

// SessionKind is the Kind of the ObjectRef in the *errs.NotFoundError of
// SessionReader.GetSession. A session is a runtime record, not a console
// object.
const SessionKind core.Kind = "Session"

// SessionReader reads, read-only, the sessions (conversations) a runtime
// recorded for the Runtime Agents of one Worker: the Worker session viewer
// (docs/00-inputs.md §28; docs/02 FR-241, FR-242). It never writes to the
// runtime. Which console users may call what is the API's business, not the
// reader's.
//
// The kagent implementation is package runtime/kagent/sessions.
type SessionReader interface {
	// ListSessions returns the sessions of the scope's Runtime Agents whose
	// caller is one of the scope's Endpoints, newest first (LastActivity
	// descending, then ID). An empty scope returns an empty list. Errors:
	// *errs.UnavailableError{runtime}.
	ListSessions(ctx context.Context, scope SessionScope) ([]SessionSummary, error)
	// GetSession returns one session of the scope with its transcript.
	// Errors: *errs.NotFoundError{Kind: SessionKind} when no Runtime Agent
	// and Endpoint of the scope has a session with that id;
	// *errs.UnavailableError{runtime}.
	GetSession(ctx context.Context, scope SessionScope, id string) (*Session, error)
}

// SessionScope says whose sessions to read: the Worker's Runtime Agents and
// the Endpoints whose callers the runtime records as the session owners.
type SessionScope struct {
	Worker        string
	RuntimeAgents []SessionAgent
	Endpoints     []string
}

// SessionAgent is one Runtime Agent of the Worker (<worker>-<model>).
type SessionAgent struct {
	Name  string
	Model string
}

// SessionSummary is the metadata of one session: no conversation content.
type SessionSummary struct {
	ID           string
	RuntimeAgent string
	Model        string
	Endpoint     string // the Endpoint whose caller owns the session
	Started      time.Time
	LastActivity time.Time
}

// Session is one session with its transcript.
type Session struct {
	SessionSummary
	// Events is the transcript in time order.
	Events []SessionEvent
	// JSONL is the complete session in the runtime's own record format, one
	// JSON object per line, for download.
	JSONL []byte
}

// SessionEventKind is the kind of a transcript entry.
type SessionEventKind string

// The kinds of transcript entries.
const (
	EventMessage    SessionEventKind = "message"    // Role, Text
	EventThought    SessionEventKind = "thought"    // the model's reasoning; Role agent, Text
	EventToolCall   SessionEventKind = "toolCall"   // Tool, CallID, Data = arguments (JSON)
	EventToolResult SessionEventKind = "toolResult" // Tool, CallID, Data = result (JSON)
	EventStatus     SessionEventKind = "status"     // Text = state, e.g. "failed: <message>"
)

// The roles of a message.
const (
	RoleUser  = "user"
	RoleAgent = "agent"
)

// SessionEvent is one transcript entry.
type SessionEvent struct {
	Time   time.Time // zero when the runtime recorded none
	Kind   SessionEventKind
	Role   string // user | agent (message, thought)
	Text   string // message and thought: markdown text; status: the state
	Tool   string // toolCall, toolResult: the tool's name
	CallID string // toolCall, toolResult: pairs a result with its call
	Data   string // toolCall: arguments; toolResult: result (JSON text)
}
