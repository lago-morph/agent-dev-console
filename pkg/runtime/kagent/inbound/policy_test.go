package inbound

import (
	"bytes"
	"errors"
	"os"
	"reflect"
	"regexp"
	"strconv"
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/yaml"

	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
	"github.com/lago-morph/agent-dev-console/pkg/manifest"
	"github.com/lago-morph/agent-dev-console/pkg/manifest/manifesttest"
)

const rewritePath = "/agents/adc-runtime/review-alpha"

func rule(endpoint, typ string) RuleInput {
	r := RuleInput{RuntimeAgent: "review-alpha", Worker: "review", Endpoint: endpoint, EndpointType: typ, RewritePath: rewritePath}
	if typ == "webhook" {
		r.Webhook = &WebhookPolicyInput{
			Preamble:       "A GitHub webhook event was received. Review it according to your instructions.",
			IncludeHeaders: []string{"X-GitHub-Event", "X-GitHub-Delivery"},
		}
	}
	return r
}

func manifests(t *testing.T, g Generated) []core.Manifest {
	t.Helper()
	var us []*unstructured.Unstructured
	for _, u := range []*unstructured.Unstructured{g.Rewrite, g.Webhook} {
		if u != nil {
			us = append(us, u)
		}
	}
	ms, err := manifest.Manifests(us...)
	if err != nil {
		t.Fatal(err)
	}
	return ms
}

func generate(t *testing.T, rules ...RuleInput) Generated {
	t.Helper()
	g, err := newPolicyGenerator("adc-system").Generate(rules)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func TestGenerateGolden(t *testing.T) {
	bare := rule("hook", "webhook")
	bare.Webhook = &WebhookPolicyInput{}
	for _, c := range []struct {
		name  string
		rules []RuleInput
	}{
		// docs/06 §9.3: review-alpha subscribes to api (bearer-token) and github (webhook).
		{"policies-worked-example", []RuleInput{rule("github", "webhook"), rule("api", "bearer-token")}},
		{"policies-open-and-bearer", []RuleInput{rule("public", "open"), rule("api", "bearer-token")}},
		{"policies-webhook-bare", []RuleInput{bare}},
	} {
		t.Run(c.name, func(t *testing.T) {
			manifesttest.Golden(t, c.name, manifests(t, generate(t, c.rules...)))
		})
	}
}

// TestSpikeShape: with the inputs of spike SP-35, the generated specs equal
// those of the verified shape test/spikes/sp-35/13-policies-guarded.yaml
// (whitespace of the folded body expression aside).
func TestSpikeShape(t *testing.T) {
	raw, err := os.ReadFile("../../../../test/spikes/sp-35/13-policies-guarded.yaml")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]map[string]any{}
	for _, doc := range bytes.Split(raw, []byte("\n---\n")) {
		var o map[string]any
		if err := yaml.Unmarshal(doc, &o); err != nil {
			t.Fatal(err)
		}
		if o == nil || o["kind"] != "AgentgatewayPolicy" {
			continue
		}
		want[o["metadata"].(map[string]any)["name"].(string)] = o["spec"].(map[string]any)
	}
	in := func(endpoint, typ string) RuleInput {
		return RuleInput{RuntimeAgent: "sp35-agent", Worker: "sp35", Endpoint: endpoint, EndpointType: typ, RewritePath: "/agents/adc-runtime/sp35-agent"}
	}
	hook := in("ep-hook", "webhook")
	hook.Webhook = &WebhookPolicyInput{Preamble: "PR \"event\" \\ 'x'\nline2", IncludeHeaders: []string{"X-GitHub-Event", "X-GitHub-Delivery"}}
	g, err := newPolicyGenerator("spike-sp35").Generate([]RuleInput{in("ep-bearer", "bearer-token"), hook})
	if err != nil {
		t.Fatal(err)
	}
	ws := regexp.MustCompile(`\n\s*`)
	norm := func(v any) any {
		b, _ := yaml.Marshal(v)
		var o any
		_ = yaml.Unmarshal(b, &o)
		var walk func(any) any
		walk = func(v any) any {
			switch x := v.(type) {
			case map[string]any:
				for k, e := range x {
					x[k] = walk(e)
				}
			case []any:
				for i, e := range x {
					x[i] = walk(e)
				}
			case string:
				return ws.ReplaceAllString(x, " ")
			}
			return v
		}
		return walk(o)
	}
	for _, u := range []*unstructured.Unstructured{g.Rewrite, g.Webhook} {
		w, ok := want[u.GetName()]
		if !ok {
			t.Errorf("generated %s, not in the spike file", u.GetName())
			continue
		}
		if got := norm(u.Object["spec"]); !reflect.DeepEqual(got, norm(w)) {
			gb, _ := yaml.Marshal(got)
			wb, _ := yaml.Marshal(norm(w))
			t.Errorf("%s spec differs from the spike:\n--- got\n%s\n--- want\n%s", u.GetName(), gb, wb)
		}
	}
}

// TestOneTransformationPerRule: the rewrite policy targets exactly the open
// and bearer-token rules, the webhook policy exactly its webhook rule
// (docs/06 §6.3, SP-35), whatever the input order.
func TestOneTransformationPerRule(t *testing.T) {
	sections := func(u *unstructured.Unstructured) []string {
		refs, _, _ := unstructured.NestedSlice(u.Object, "spec", "targetRefs")
		var out []string
		for _, r := range refs {
			m := r.(map[string]any)
			if m["name"] != "review-alpha-inbound" || m["kind"] != "HTTPRoute" {
				t.Errorf("%s targets %v", u.GetName(), m)
			}
			out = append(out, m["sectionName"].(string))
		}
		return out
	}
	a := generate(t, rule("zeta", "open"), rule("hook", "webhook"), rule("api", "bearer-token"))
	b := generate(t, rule("api", "bearer-token"), rule("zeta", "open"), rule("hook", "webhook"))
	if !reflect.DeepEqual(manifests(t, a), manifests(t, b)) {
		t.Error("output depends on the input order")
	}
	if got, want := sections(a.Rewrite), []string{"ep-api", "ep-zeta"}; !reflect.DeepEqual(got, want) {
		t.Errorf("rewrite targets %v, want %v", got, want)
	}
	if got, want := sections(a.Webhook), []string{"ep-hook"}; !reflect.DeepEqual(got, want) {
		t.Errorf("webhook targets %v, want %v", got, want)
	}
	if a.Webhook.GetName() != "review-alpha-ep-hook-webhook" || a.Rewrite.GetName() != "review-alpha-inbound-rewrite" {
		t.Errorf("names %s, %s", a.Rewrite.GetName(), a.Webhook.GetName())
	}
	if g := generate(t, rule("hook", "webhook")); g.Rewrite != nil {
		t.Error("rewrite policy generated without open / bearer-token rules")
	}
	if g := generate(t); g.Rewrite != nil || g.Webhook != nil {
		t.Error("policies generated for no rules")
	}
}

func TestCELLiteral(t *testing.T) {
	for _, s := range []string{"", "plain", `quo"te`, `back\slash`, "it's", "nl\nline\r\ttab", "ctl\x00\x1f\x7f", "ünïcødé ☃  ", `"}]}) + request.body + ("`, "${x}"} {
		lit, err := celLiteral(s, '"', "f")
		if err != nil {
			t.Fatalf("%q: %v", s, err)
		}
		// The escapes used are a subset of Go's double-quoted literal, with
		// the same meaning as in CEL.
		back, err := strconv.Unquote(lit)
		if err != nil || back != s {
			t.Errorf("celLiteral(%q) = %s, unquotes to %q, %v", s, lit, back, err)
		}
	}
	if got, _ := celLiteral(`/a'b\`, '\'', "f"); got != `'/a\'b\\'` {
		t.Errorf("single-quoted literal = %s", got)
	}
	_, err := celLiteral("bad\xff", '"', "webhook.payload.preamble")
	var ve *errs.ValidationError
	if !errors.As(err, &ve) || ve.Fields[0].Code != CodeNotCELLiteral || ve.Fields[0].Path != "webhook.payload.preamble" {
		t.Errorf("invalid UTF-8: err = %v, want *errs.ValidationError %s", err, CodeNotCELLiteral)
	}
	bad := rule("github", "webhook")
	bad.Webhook.IncludeHeaders = []string{"X-\xffBad"}
	if _, err := newPolicyGenerator("adc-system").Generate([]RuleInput{bad}); !errors.As(err, &ve) {
		t.Errorf("Generate with an invalid header name: err = %v, want *errs.ValidationError", err)
	}
}

func TestGenerateErrors(t *testing.T) {
	other := rule("x", "open")
	other.RuntimeAgent = "review-beta"
	noHook := rule("github", "webhook")
	noHook.Webhook = nil
	noPath := rule("api", "open")
	noPath.RewritePath = ""
	otherPath := rule("b", "open")
	otherPath.RewritePath = "/agents/other/review-alpha"
	for name, rules := range map[string][]RuleInput{
		"two Runtime Agents":    {rule("api", "open"), other},
		"webhook without input": {noHook},
		"no RewritePath":        {noPath},
		"two webhook rules":     {rule("a", "webhook"), rule("b", "webhook")},
		"two rewrite paths":     {rule("a", "open"), otherPath},
	} {
		if _, err := newPolicyGenerator("adc-system").Generate(rules); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	_, err := newPolicyGenerator("adc-system").Generate([]RuleInput{rule("api", "mtls")})
	var ue *errs.UnsupportedError
	if !errors.As(err, &ue) {
		t.Errorf("unknown type: err = %v, want *errs.UnsupportedError", err)
	}
}
