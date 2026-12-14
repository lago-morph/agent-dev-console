package prompt

import (
	"bytes"
	"context"
	_ "embed" // the shipped section templates
	"fmt"
	"io"
	"strings"
	"text/template"

	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
)

// DefaultCloneInstructionsTemplate is the built-in clone-instructions template
// (docs/06 §5.2), used when Helm gitRepositories.cloneInstructionsTemplate is
// "". Variables: .Name .CloneURL .Directory .GatewayHeaderName
// .GatewayHeaderPlaceholder .WorkerName. The built-in template sets the
// clone's git identity to the Worker: user.name <worker>, user.email
// <worker>@noreply.invalid (docs/09 A-73; bead adc-6yi.9).
//
//go:embed templates/git.tmpl
var DefaultCloneInstructionsTemplate string

//go:embed templates/connections.tmpl
var connectionsTemplate string

// Defaults of Config (docs/04 §9.1 runtime.egressGateway.tokenHeader; docs/06
// §5.2 placeholder value).
const (
	DefaultGatewayHeaderName        = "X-ADC-Gateway-Token"
	DefaultGatewayHeaderPlaceholder = "kagent-credential-injected"
)

// Generated section ids (Segment.Name of generated segments). They equal the
// keys of the Worker ConfigMap (docs/06 §5.1, §5.2).
const (
	SectionConnections = "connections"
	SectionGitPrefix   = "git." // + GitRepository name
)

// Field error codes of Render.
const (
	CodeUnknownPrompt    = "UnknownPrompt"
	CodeInvalidChainItem = "InvalidChainItem"
	CodeNULCharacter     = "NulCharacter"
)

// Config is the Helm configuration of the renderer.
type Config struct {
	// CloneInstructionsTemplate is Helm gitRepositories.cloneInstructionsTemplate
	// ("" = DefaultCloneInstructionsTemplate).
	CloneInstructionsTemplate string
	// GatewayHeaderName is Helm runtime.egressGateway.tokenHeader ("" =
	// DefaultGatewayHeaderName).
	GatewayHeaderName string
	// GatewayHeaderPlaceholder is the value agents send in that header; the
	// gateway replaces it ("" = DefaultGatewayHeaderPlaceholder; docs/06 §5.2,
	// SP-02: any value works).
	GatewayHeaderPlaceholder string
}

type renderer struct {
	cfg         Config
	connections *template.Template
	git         *template.Template
}

var _ PromptRenderer = (*renderer)(nil)

// New returns the Prompt Renderer (docs/04 §3.13). It fails when the clone
// template does not parse (a start-up error naming the Helm key).
func New(cfg Config) (PromptRenderer, error) {
	if cfg.CloneInstructionsTemplate == "" {
		cfg.CloneInstructionsTemplate = DefaultCloneInstructionsTemplate
	}
	if cfg.GatewayHeaderName == "" {
		cfg.GatewayHeaderName = DefaultGatewayHeaderName
	}
	if cfg.GatewayHeaderPlaceholder == "" {
		cfg.GatewayHeaderPlaceholder = DefaultGatewayHeaderPlaceholder
	}
	git, err := template.New("git").Option("missingkey=error").Parse(cfg.CloneInstructionsTemplate)
	if err != nil {
		return nil, fmt.Errorf("gitRepositories.cloneInstructionsTemplate: %w", err)
	}
	// A template naming an unknown variable fails here, not at the first save.
	if err := git.Execute(io.Discard, gitData{}); err != nil {
		return nil, fmt.Errorf("gitRepositories.cloneInstructionsTemplate: %w", err)
	}
	conns := template.Must(template.New("connections").Option("missingkey=error").Parse(connectionsTemplate))
	return &renderer{cfg: cfg, connections: conns, git: git}, nil
}

// Render implements PromptRenderer.
//
// Every segment's Text is its value with trailing newlines ("\n", "\r")
// trimmed, followed by exactly one "\n" (docs/00 §19.6 Q-48; the value is
// what the runtime stores, the "\n" is the line end of its include line,
// docs/06 §5.1). Other bytes, CRLF inside the text included, are kept. Text is
// the concatenation of the segments: the chain items in order, then the
// "connections" section (if any Connection or GitRepository), then one
// "git.<name>" section per GitRepository in input order. An inline item at
// chain index i is named "inline[i]" (0-based, as the error paths
// chain[i]; the runtime key of docs/06 §5.1 is inline-<i+1>).
func (r *renderer) Render(_ context.Context, in RenderInput) (Rendered, error) {
	var fe []errs.FieldError
	var segs []Segment
	for i, it := range in.Chain {
		path := fmt.Sprintf("chain[%d]", i)
		switch {
		case it.PromptRef != "" && it.Inline != "":
			fe = append(fe, errs.FieldError{Path: path, Code: CodeInvalidChainItem, Message: "item has both promptRef and inline text"})
		case it.PromptRef == "" && it.Inline == "":
			fe = append(fe, errs.FieldError{Path: path, Code: CodeInvalidChainItem, Message: "item has neither promptRef nor inline text"})
		case it.PromptRef != "":
			text, ok := in.Prompts[it.PromptRef]
			if !ok {
				fe = append(fe, errs.FieldError{Path: path + ".promptRef", Code: CodeUnknownPrompt, Message: fmt.Sprintf("Prompt %q not found", it.PromptRef)})
				continue
			}
			if strings.ContainsRune(text, 0) {
				fe = append(fe, errs.FieldError{Path: path + ".promptRef", Code: CodeNULCharacter, Message: fmt.Sprintf("Prompt %q contains a NUL character", it.PromptRef)})
				continue
			}
			segs = append(segs, segment(SegmentSourcePrompt, it.PromptRef, text))
		default:
			if strings.ContainsRune(it.Inline, 0) {
				fe = append(fe, errs.FieldError{Path: path + ".text", Code: CodeNULCharacter, Message: "inline text contains a NUL character"})
				continue
			}
			segs = append(segs, segment(SegmentSourceInline, fmt.Sprintf("inline[%d]", i), it.Inline))
		}
	}
	if len(fe) > 0 {
		return Rendered{}, &errs.ValidationError{Fields: fe}
	}

	if len(in.Connections) > 0 {
		text, err := r.execute(r.connections, r.connectionsData(in.Connections))
		if err != nil {
			return Rendered{}, err
		}
		segs = append(segs, segment(SegmentSourceGenerated, SectionConnections, text))
	}
	for _, g := range in.GitRepos {
		text, err := r.execute(r.git, gitData{
			Name: g.Name, CloneURL: g.GatewayURL, Directory: g.CloneDirectory, WorkerName: in.WorkerName,
			GatewayHeaderName: r.cfg.GatewayHeaderName, GatewayHeaderPlaceholder: r.cfg.GatewayHeaderPlaceholder,
		})
		if err != nil {
			return Rendered{}, err
		}
		segs = append(segs, segment(SegmentSourceGenerated, SectionGitPrefix+g.Name, text))
	}

	var b strings.Builder
	for _, s := range segs {
		b.WriteString(s.Text)
	}
	return Rendered{Segments: segs, Text: b.String()}, nil
}

// TrimValue removes trailing newlines ("\n", "\r") from a text: the value a
// segment's text is built from (Segment.Text == TrimValue(text) + "\n").
func TrimValue(s string) string { return strings.TrimRight(s, "\r\n") }

func segment(src SegmentSource, name, text string) Segment {
	return Segment{Source: src, Name: name, Text: TrimValue(text) + "\n"}
}

func (r *renderer) execute(t *template.Template, data any) (string, error) {
	var b bytes.Buffer
	if err := t.Execute(&b, data); err != nil {
		return "", fmt.Errorf("render %s section: %w", t.Name(), err)
	}
	return b.String(), nil
}

type gitData struct {
	Name, CloneURL, Directory, WorkerName       string
	GatewayHeaderName, GatewayHeaderPlaceholder string
}

type connectionsData struct {
	GatewayHeaderName, GatewayHeaderPlaceholder string
	Connections                                 []connectionData
}

type connectionData struct {
	Name, Description string
	Origins           []originData
}

type originData struct{ BaseURL, Origin, Allowed string }

func (r *renderer) connectionsData(conns []ConnectionInfo) connectionsData {
	d := connectionsData{GatewayHeaderName: r.cfg.GatewayHeaderName, GatewayHeaderPlaceholder: r.cfg.GatewayHeaderPlaceholder}
	for _, c := range conns {
		cd := connectionData{Name: c.Name, Description: inert(c.Description)}
		for _, o := range c.Origins {
			cd.Origins = append(cd.Origins, originData{BaseURL: o.BaseURL, Origin: o.Origin, Allowed: allowed(o.Rules)})
		}
		d.Connections = append(d.Connections, cd)
	}
	return d
}

// inert keeps user text inside its list entry: surrounding whitespace is
// removed and every further line is indented, so that it cannot start a line
// of its own (e.g. a "## Fake section" heading, docs/07 IT-PRS-04). The text
// is data of the template and never evaluated.
func inert(s string) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n"))
	return strings.ReplaceAll(s, "\n", "\n    ")
}

// allowed renders an origin's rules: "any method, any path" without rules
// (docs/00 §20.5), else "<methods> <prefix>/…" per rule, joined with "; ".
func allowed(rules []RuleInfo) string {
	if len(rules) == 0 {
		return "any method, any path"
	}
	parts := make([]string, len(rules))
	for i, ru := range rules {
		parts[i] = strings.Join(ru.Methods, ", ") + " " + strings.TrimRight(ru.Path, "/") + "/…"
	}
	return strings.Join(parts, "; ")
}
