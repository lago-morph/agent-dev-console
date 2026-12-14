package prompt

import "context"

// ChainItem is one item of a Worker's system-prompt chain: exactly one of
// PromptRef / Inline.
type ChainItem struct {
	PromptRef string
	Inline    string
}

// GitRepoInfo is what the generated clone section needs of one GitRepository.
type GitRepoInfo struct {
	Name, RemoteURL string
	// GatewayURL is the gateway clone URL (docs/06 §3.5), computed.
	GatewayURL string
	// CloneDirectory is Helm gitRepositories.cloneRoot + "/" + Name (docs/00
	// §20.9); the template is always the Helm one.
	CloneDirectory string
}

// RenderInput is the input of one rendering. Prompts come from one git tree.
type RenderInput struct {
	WorkerName string
	ModelName  string // generated sections are identical for all Models
	Chain      []ChainItem
	Prompts    map[string]string // name -> text
	GitRepos   []GitRepoInfo
	// Connections feed the generated "connections" section (docs/06 §5.2,
	// FR-102): every Connection and GitRepository the Worker uses, in Worker
	// order (connectionRefs, then gitRepositoryRefs).
	//
	// docs/04 §4.2.7 declares Connections []string (names only), which cannot
	// render the section's description, agent-facing base URLs and allowed
	// methods/paths. Provisional decision (bead adc-xq7.1,
	// docs/owner-review/2026-12-14-orch/adc-xq7.1.md).
	Connections []ConnectionInfo
}

// ConnectionInfo is what the "connections" section needs of one Connection
// or GitRepository (docs/06 §5.2; docs/05 §5 derived data).
type ConnectionInfo struct {
	Name        string
	Description string // user text; rendered inert
	Origins     []OriginInfo
}

// OriginInfo is one egress origin of a Connection (a GitRepository has the
// one derived origin "git", docs/06 §3.5).
type OriginInfo struct {
	// BaseURL is the agent-facing base URL
	// http://<gw>-<c>.<console-ns>.svc.cluster.local:<port>/<o> (docs/06
	// §2.3), computed by the generator core.
	BaseURL string
	Origin  string // the real origin, e.g. https://api.github.com
	// Rules are the allowed method/path-prefix pairs; empty = any method, any
	// path (docs/00 §20.5). A GitRepository has GET and POST on the path of
	// its url (docs/06 §3.5).
	Rules []RuleInfo
}

// RuleInfo is one allowed rule of an origin.
type RuleInfo struct {
	Methods []string // e.g. GET, HEAD
	Path    string   // path prefix below the origin, e.g. /repos/acme/widgets
}

// SegmentSource says where a Segment comes from.
type SegmentSource string

// The segment sources.
const (
	SegmentSourcePrompt    SegmentSource = "prompt"
	SegmentSourceInline    SegmentSource = "inline"
	SegmentSourceGenerated SegmentSource = "generated"
)

// Segment is one part of a rendered system prompt.
type Segment struct {
	Source SegmentSource
	Name   string // Prompt name, "inline[i]" or generated section id
	Text   string
}

// Rendered is a rendered system prompt. Text is the chain segments, each
// followed by "\n" (docs/00 §19.6 Q-48), then the generated sections; it
// equals the join of Segments.
type Rendered struct {
	Segments []Segment
	Text     string
}

// PromptRenderer renders the system prompt of a Worker (docs/04 §3.13,
// §4.2.7; docs/06 §5).
type PromptRenderer interface {
	// Render is a pure function of its input (byte-identical output for equal
	// input). Every PromptRef must be present in in.Prompts. Errors:
	// *errs.ValidationError (unknown Prompt at chain[i].promptRef; an item
	// with both or neither of PromptRef / Inline).
	Render(ctx context.Context, in RenderInput) (Rendered, error)
}
