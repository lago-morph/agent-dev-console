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
	WorkerName  string
	ModelName   string // generated sections are identical for all Models
	Chain       []ChainItem
	Prompts     map[string]string // name -> text
	GitRepos    []GitRepoInfo
	Connections []string // for the egress-usage section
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
