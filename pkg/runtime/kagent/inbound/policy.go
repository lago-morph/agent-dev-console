package inbound

import (
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
	"github.com/lago-morph/agent-dev-console/pkg/inbound"
	"github.com/lago-morph/agent-dev-console/pkg/manifest"
)

// RuleInput describes one ep-<e> rule of HTTPRoute <a>-inbound.
type RuleInput struct {
	RuntimeAgent string // <worker>-<model>
	Worker       string // owner label
	Endpoint     string
	EndpointType string              // open | webhook | bearer-token
	RewritePath  string              // e.g. /agents/<runtime-ns>/review-alpha
	Webhook      *WebhookPolicyInput // webhook only
}

// WebhookPolicyInput comes from the Endpoint's webhook.payload
// (v1alpha1.WebhookPayload: preamble, includeHeaders).
type WebhookPolicyInput struct {
	Preamble       string
	IncludeHeaders []string // never authentication headers (DM-INV-42)
}

// Generated holds the agentgateway objects (docs/06 §6.3, §6.4) as manifests
// for the GitOps commit.
type Generated struct {
	// Rewrite is AgentgatewayPolicy <a>-inbound-rewrite: ":path" = the CEL
	// string literal of RewritePath (drops the path rest and the query). It
	// targets the open / bearer-token rules only (SP-35).
	Rewrite *unstructured.Unstructured
	// Webhook is AgentgatewayPolicy <a>-ep-<e>-webhook, for a webhook rule
	// only.
	Webhook *unstructured.Unstructured
}

// Object identities of the generated policies (docs/06 §6.3, §6.4).
const (
	policyAPIVersion = "agentgateway.dev/v1alpha1"
	policyKind       = "AgentgatewayPolicy"
	routeGroup       = "gateway.networking.k8s.io"
	routeKind        = "HTTPRoute"
)

// CodeNotCELLiteral is the field error code of a value that cannot be
// rendered as a CEL string literal (docs/04 §4.2.16 *ValidationError).
const CodeNotCELLiteral = "NotRepresentableAsCELLiteral"

// WebhookMaxBytes is buffer.request.maxBytes of every webhook policy: the
// largest webhook body agentgateway buffers for the wrap (413 above it;
// docs/06 §6.4, SP-35). Provisional default for the open owner question
// docs/09 A-51 (docs/owner-review/2026-12-14-orch/adc-w0t.md C-7).
const WebhookMaxBytes = "16Mi"

// InboundRouteName is the name of the per Runtime Agent inbound HTTPRoute
// whose rules the policies target (docs/06 §6.3).
func InboundRouteName(runtimeAgent string) string { return runtimeAgent + "-inbound" }

// RuleName is the name of the rule of an Endpoint in that route.
func RuleName(endpoint string) string { return "ep-" + endpoint }

// RewritePolicyName and WebhookPolicyName are the policy names of docs/06
// §1.2.
func RewritePolicyName(runtimeAgent string) string { return runtimeAgent + "-inbound-rewrite" }

// WebhookPolicyName: see RewritePolicyName.
func WebhookPolicyName(runtimeAgent, endpoint string) string {
	return runtimeAgent + "-ep-" + endpoint + "-webhook"
}

// policyGenerator renders the inbound agentgateway policies. The content of the
// webhook policy is docs/04 §4.2.16 and docs/06 §6.4; of it, the body limit
// (buffer.request.maxBytes), the handling of non-UTF-8 bodies, the answer to
// a JSON-RPC error and the messageId of a redelivery are open owner questions
// (docs/09 A-51, A-52, A-53, Q-60). It is safe for concurrent use.
type policyGenerator struct {
	namespace string
}

// newPolicyGenerator returns a generator whose policies live in the console namespace
// (next to the HTTPRoute <a>-inbound they target).
func newPolicyGenerator(consoleNamespace string) *policyGenerator {
	return &policyGenerator{namespace: consoleNamespace}
}

// Generate renders the policies of the rules of one Runtime Agent. It takes
// the rules sorted by Endpoint, each with a non-empty RewritePath; webhook
// rules carry Webhook. The output is deterministic. The preamble and header
// names are rendered as escaped CEL string literals, never as expression
// text. Every webhook rule has exactly one webhook policy and is not a target
// of the rewrite policy; every open / bearer-token rule has one targetRefs
// entry in the rewrite policy (one transformation per rule). Errors:
// *errs.ValidationError (not representable as a CEL literal),
// *errs.UnsupportedError. Rewrite is nil when no rule is open or
// bearer-token (a policy without targets is not generated). Generated has
// room for one webhook policy, so a call carries at most one webhook rule;
// callers generate the policies of several webhook rules with one call each.
// Precondition violations (no or mixed Runtime Agents, an empty RewritePath,
// a webhook rule without Webhook, two webhook rules, different rewrite paths
// on the open / bearer-token rules) are plain errors.
func (g *policyGenerator) Generate(rules []RuleInput) (Generated, error) {
	var out Generated
	if len(rules) == 0 {
		return out, nil
	}
	sorted := append([]RuleInput(nil), rules...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Endpoint < sorted[j].Endpoint })
	agent, worker := sorted[0].RuntimeAgent, sorted[0].Worker
	var rewrite []RuleInput
	for _, r := range sorted {
		switch {
		case r.RuntimeAgent == "" || r.RuntimeAgent != agent || r.Worker != worker:
			return Generated{}, fmt.Errorf("inbound: rules of more than one Runtime Agent (%s/%s, %s/%s)", worker, agent, r.Worker, r.RuntimeAgent)
		case r.Endpoint == "" || r.RewritePath == "":
			return Generated{}, fmt.Errorf("inbound: rule %q of %s has no Endpoint or RewritePath", r.Endpoint, agent)
		}
		switch r.EndpointType {
		case inbound.TypeOpen, inbound.TypeBearerToken:
			if len(rewrite) > 0 && rewrite[0].RewritePath != r.RewritePath {
				return Generated{}, fmt.Errorf("inbound: rules of %s with different rewrite paths %q, %q", agent, rewrite[0].RewritePath, r.RewritePath)
			}
			rewrite = append(rewrite, r)
		case inbound.TypeWebhook:
			if r.Webhook == nil {
				return Generated{}, fmt.Errorf("inbound: webhook rule %s of %s has no Webhook input", r.Endpoint, agent)
			}
			if out.Webhook != nil {
				return Generated{}, fmt.Errorf("inbound: more than one webhook rule for %s in one call", agent)
			}
			u, err := g.webhook(r)
			if err != nil {
				return Generated{}, err
			}
			out.Webhook = u
		default:
			return Generated{}, &errs.UnsupportedError{Feature: fmt.Sprintf("Endpoint type %q", r.EndpointType)}
		}
	}
	if len(rewrite) > 0 {
		u, err := g.rewrite(rewrite)
		if err != nil {
			return Generated{}, err
		}
		out.Rewrite = u
	}
	return out, nil
}

func (g *policyGenerator) policy(name string, r RuleInput) *unstructured.Unstructured {
	return manifest.New(policyAPIVersion, policyKind, g.namespace, name,
		manifest.Owner{Kind: core.KindWorker, Name: r.Worker, RuntimeAgent: r.RuntimeAgent})
}

func targetRef(r RuleInput) map[string]any {
	return map[string]any{
		"group": routeGroup, "kind": routeKind,
		"name": InboundRouteName(r.RuntimeAgent), "sectionName": RuleName(r.Endpoint),
	}
}

func header(name, value string) map[string]any { return map[string]any{"name": name, "value": value} }

// rewrite is <a>-inbound-rewrite (docs/06 §6.3): one targetRefs entry per
// open / bearer-token rule; ":path" set to the CEL literal of the kagent
// path, which drops the path rest and the query (SP-36).
func (g *policyGenerator) rewrite(rules []RuleInput) (*unstructured.Unstructured, error) {
	path, err := celLiteral(rules[0].RewritePath, '\'', "RewritePath")
	if err != nil {
		return nil, err
	}
	refs := make([]any, 0, len(rules))
	for _, r := range rules {
		refs = append(refs, targetRef(r))
	}
	u := g.policy(RewritePolicyName(rules[0].RuntimeAgent), rules[0])
	u.Object["spec"] = map[string]any{
		"targetRefs": refs,
		"traffic": map[string]any{
			"transformation": map[string]any{
				"request": map[string]any{"set": []any{header(":path", path)}},
			},
		},
	}
	return u, nil
}

// webhook is <a>-ep-<e>-webhook (docs/06 §6.4, golden shape
// test/spikes/sp-35/13-policies-guarded.yaml): 405 for non-POST; every POST
// body wrapped into an async A2A 1.0 SendMessage (A-41) with the preamble
// and the included headers; 202 {"taskId"} when kagent answers with a task,
// otherwise pass-through (A-53). It is the only transformation on its rule
// and sets ":path" itself (SP-35).
func (g *policyGenerator) webhook(r RuleInput) (*unstructured.Unstructured, error) {
	path, err := celLiteral(r.RewritePath, '\'', "RewritePath")
	if err != nil {
		return nil, err
	}
	text, err := messageText(r.Webhook)
	if err != nil {
		return nil, err
	}
	body := `toJson({"jsonrpc": "2.0", "id": uuid(), "method": "SendMessage", ` +
		`"params": {"configuration": {"returnImmediately": true}, ` +
		`"message": {"messageId": uuid(), "role": "ROLE_USER", "parts": [{"text": ` + text + `}]}}})`
	const hasTask = "coalesce(json(response.body).result.task.id, '') != ''"
	u := g.policy(WebhookPolicyName(r.RuntimeAgent, r.Endpoint), r)
	u.Object["spec"] = map[string]any{
		"targetRefs": []any{targetRef(r)},
		"traffic": map[string]any{
			"buffer": map[string]any{"request": map[string]any{"maxBytes": WebhookMaxBytes}},
			"directResponse": map[string]any{
				"conditional": []any{map[string]any{
					"condition": "request.method != 'POST'",
					"policy": map[string]any{
						"status":  int64(405),
						"headers": []any{header("Allow", "'POST'"), header("Content-Type", "'application/json'")},
						"body":    `{"error":"methodNotAllowed"}`,
					},
				}},
			},
			"transformation": map[string]any{
				"conditional": []any{map[string]any{
					"condition": "request.method == 'POST'",
					"policy": map[string]any{
						"request": map[string]any{
							"set": []any{
								header(":path", path),
								header("Content-Type", "'application/json'"),
								header("A2A-Version", "'1.0'"),
							},
							"body": body,
						},
						"response": map[string]any{
							"set":  []any{header(":status", hasTask+" ? 202 : response.code")},
							"body": hasTask + " ? toJson({'taskId': json(response.body).result.task.id}) : string(response.body)",
						},
					},
				}},
			},
		},
	}
	return u, nil
}

// messageText is the CEL expression of the message text: the preamble, one
// "<Header>: <value>" line per included header (value read at run time with
// request.headers.join(), so a repeated header is "a,b"; a missing one is
// empty) and the raw body, the parts separated by a blank line. An empty
// preamble and an empty header list are left out.
func messageText(w *WebhookPolicyInput) (string, error) {
	var parts []string
	if w.Preamble != "" {
		p, err := celLiteral(w.Preamble, '"', "webhook.payload.preamble")
		if err != nil {
			return "", err
		}
		parts = append(parts, p)
	}
	if len(w.IncludeHeaders) > 0 {
		lines := make([]string, 0, len(w.IncludeHeaders))
		for i, h := range w.IncludeHeaders {
			field := fmt.Sprintf("webhook.payload.includeHeaders[%d]", i)
			label, err := celLiteral(h+": ", '"', field)
			if err != nil {
				return "", err
			}
			key, err := celLiteral(strings.ToLower(h), '"', field)
			if err != nil {
				return "", err
			}
			lines = append(lines, label+` + default(request.headers.join()[`+key+`], "")`)
		}
		parts = append(parts, strings.Join(lines, ` + "\n" + `))
	}
	parts = append(parts, "string(request.body)")
	return strings.Join(parts, ` + "\n\n" + `), nil
}

// celLiteral renders s as a CEL string literal in the given quote (' or "),
// never as expression text: backslash, the quote and every control
// character are escaped (\\, \" or \', \n, \r, \t, \xHH); other characters,
// non-ASCII included, are kept. A string that is not valid UTF-8 cannot be a
// CEL literal (*errs.ValidationError on field).
func celLiteral(s string, quote byte, field string) (string, error) {
	if !utf8.ValidString(s) {
		return "", &errs.ValidationError{Fields: []errs.FieldError{{
			Path: field, Code: CodeNotCELLiteral, Message: "not valid UTF-8, cannot be rendered as a CEL string literal",
		}}}
	}
	var b strings.Builder
	b.WriteByte(quote)
	for _, c := range s {
		switch c {
		case '\\':
			b.WriteString(`\\`)
		case rune(quote):
			b.WriteByte('\\')
			b.WriteByte(quote)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if c < 0x20 || c == 0x7f {
				fmt.Fprintf(&b, `\x%02x`, c)
			} else {
				b.WriteRune(c)
			}
		}
	}
	b.WriteByte(quote)
	return b.String(), nil
}
