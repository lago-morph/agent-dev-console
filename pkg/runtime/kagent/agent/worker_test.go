package agent

import (
	"context"
	"regexp"
	"testing"

	"sigs.k8s.io/yaml"

	"github.com/lago-morph/agent-dev-console/pkg/prompt"
	"github.com/lago-morph/agent-dev-console/pkg/runtime"
	"github.com/lago-morph/agent-dev-console/pkg/runtime/kagent/kagenttest"
)

// workerConfig returns a Config with the harness and a default template;
// chartDefault is the shipped default plus one data source (G-WORKER-CHAIN).
func workerConfig(defaultSpec map[string]any) Config {
	c := testConfig()
	c.HarnessName = "adc-kagent"
	c.DefaultTemplateSpec = defaultSpec
	return c
}

var chartDefault = map[string]any{
	"tools":          []any{},
	"skills":         []any{},
	"promptTemplate": map[string]any{"dataSources": []any{map[string]any{"name": "platform-guides", "alias": "platform-guides"}}},
}

// render renders a chain with the real Prompt Renderer (C4).
func render(t *testing.T, in prompt.RenderInput) prompt.Rendered {
	t.Helper()
	r, err := prompt.New(prompt.Config{})
	if err != nil {
		t.Fatal(err)
	}
	out, err := r.Render(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func chainInput(model string) prompt.RenderInput {
	return prompt.RenderInput{
		WorkerName: "review", ModelName: model,
		Chain:   []prompt.ChainItem{{PromptRef: "p-base"}, {Inline: "INLINE-1\n"}, {PromptRef: "p-style"}, {PromptRef: "p-base"}},
		Prompts: map[string]string{"p-base": "Base rules.\n", "p-style": "Style rules."},
	}
}

func withEgress(t *testing.T, model string) prompt.RenderInput {
	in := chainInput(model)
	in.Connections = []prompt.ConnectionInfo{{Name: "github-api", Description: "GitHub API",
		Origins: []prompt.OriginInfo{{BaseURL: "http://adc-egress.adc-system.svc.cluster.local:8080/c/github-api/api", Origin: "https://api.github.com",
			Rules: []prompt.RuleInfo{{Methods: []string{"GET"}, Path: "/repos"}}}}}}
	in.GitRepos = []prompt.GitRepoInfo{{Name: "widgets", RemoteURL: "https://github.com/acme/widgets",
		GatewayURL: "http://adc-egress.adc-system.svc.cluster.local:8080/c/widgets/git/acme/widgets", CloneDirectory: "/data/workspace/repos/widgets"}}
	return in
}

func TestGenerateWorker(t *testing.T) {
	agent := func(model string, in prompt.RenderInput, conns ...string) runtime.RuntimeAgentDesired {
		return runtime.RuntimeAgentDesired{Name: "review-" + model, Model: model, Prompt: render(t, in), Connections: conns}
	}
	for _, c := range []struct {
		golden string
		cfg    Config
		worker runtime.WorkerDesired
	}{
		// IT-RAG-05: chain [p-base, inline, p-style, p-base]; data sources:
		// default first, distinct Prompts in first-use order, adc-worker-<w>.
		{"worker-chain", workerConfig(chartDefault), runtime.WorkerDesired{Worker: "review",
			RuntimeAgents: []runtime.RuntimeAgentDesired{agent("alpha", chainInput("alpha"))}}},
		// IT-RAG-06 / IT-RA-09 (C13 objects): two Models with Connections:
		// one AgentTemplate and Agent each, egressPolicyRefs, shared
		// adc-worker-<w> with connections and git.<c>.
		{"worker-fanout", workerConfig(chartDefault), runtime.WorkerDesired{Worker: "review",
			RuntimeAgents: []runtime.RuntimeAgentDesired{
				agent("alpha", withEgress(t, "alpha"), "github-api", "widgets"),
				agent("beta", withEgress(t, "beta"), "github-api", "widgets"),
			}}},
		// IT-RAG-34: the default template's console-owned fields (the
		// Worker description among them, 06 §3.6) are
		// replaced, everything else copied verbatim, also fields the adapter
		// does not name (outputSchemaStrict; the envtest dry-run accepts
		// only fields of the pinned CRD).
		{"worker-template-merge", workerConfig(map[string]any{
			"modelConfig":        map[string]any{"name": "ignored"},
			"description":        "Platform default description",
			"systemPrompt":       "ignored {{.x}}",
			"systemPromptFrom":   map[string]any{"name": "ignored", "key": "k"},
			"promptTemplate":     map[string]any{"dataSources": []any{map[string]any{"name": "platform-guides", "alias": "guides"}}},
			"tools":              []any{map[string]any{"mcp": map[string]any{"server": map[string]any{"name": "platform-mcp", "kind": "RemoteMCPServer"}}}},
			"skills":             []any{map[string]any{"name": "review", "source": map[string]any{"oci": "registry.example.com/skills/review@sha256:0000000000000000000000000000000000000000000000000000000000000001"}}},
			"plugins":            []any{map[string]any{"source": map[string]any{"oci": "registry.example.com/plugins/lint@sha256:0000000000000000000000000000000000000000000000000000000000000002"}, "skills": []any{"lint"}}},
			"outputSchema":       map[string]any{"type": "object"},
			"outputSchemaStrict": true,
		}), runtime.WorkerDesired{Worker: "review", Description: "Reviews pull requests",
			RuntimeAgents: []runtime.RuntimeAgentDesired{agent("alpha", chainInput("alpha"))}}},
		// Only Prompts: no adc-worker-<w> data source, the ConfigMap is
		// still generated (empty); an empty default template.
		{"worker-prompts-only", workerConfig(nil), runtime.WorkerDesired{Worker: "solo",
			RuntimeAgents: []runtime.RuntimeAgentDesired{{Name: "solo-alpha", Model: "alpha",
				Prompt: render(t, prompt.RenderInput{WorkerName: "solo", ModelName: "alpha",
					Chain: []prompt.ChainItem{{PromptRef: "p-base"}}, Prompts: map[string]string{"p-base": "Base."}})}}}},
	} {
		t.Run(c.golden, func(t *testing.T) {
			out, err := New(c.cfg).Worker(c.worker)
			if err != nil {
				t.Fatal(err)
			}
			kagenttest.Golden(t, c.golden, out)
		})
	}
}

// IT-RAG-08: a Worker without Models generates nothing.
func TestGenerateWorkerZeroModels(t *testing.T) {
	out, err := New(workerConfig(chartDefault)).Worker(runtime.WorkerDesired{Worker: "idle",
		Subscriptions: []runtime.EndpointSubscription{{Endpoint: "ep-bearer", Type: "bearer-token", Enabled: true, Sides: []string{"internal"}}}})
	if err != nil || len(out) != 0 {
		t.Errorf("got %d manifests, err %v; want none", len(out), err)
	}
}

// The default template's data source aliases must not collide with the
// generated ones (docs/06 §3.6.1).
func TestGenerateWorkerAliasCollision(t *testing.T) {
	cfg := workerConfig(map[string]any{"promptTemplate": map[string]any{"dataSources": []any{
		map[string]any{"name": "x", "alias": "adc-prompt-p-base"}}}})
	_, err := New(cfg).Worker(runtime.WorkerDesired{Worker: "review",
		RuntimeAgents: []runtime.RuntimeAgentDesired{{Name: "review-alpha", Model: "alpha", Prompt: render(t, chainInput("alpha"))}}})
	if err == nil {
		t.Error("alias collision: no error")
	}
}

// The deployed prompt equals the rendered text: kagent replaces every
// include line with the stored value, so expanding the includes of the
// generated systemPrompt with the generated ConfigMap values gives
// prompt.Rendered.Text byte for byte (docs/06 §5.1; docs/00 §19.6 Q-48).
func TestGenerateWorkerIncludesMatchRendered(t *testing.T) {
	in := withEgress(t, "alpha")
	r := render(t, in)
	out, err := New(workerConfig(nil)).Worker(runtime.WorkerDesired{Worker: "review",
		RuntimeAgents: []runtime.RuntimeAgentDesired{{Name: "review-alpha", Model: "alpha", Prompt: r, Connections: []string{"github-api"}}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 3 || out[0].Kind != "ConfigMap" || out[1].Kind != "AgentTemplate" || out[2].Kind != "Agent" {
		t.Fatalf("got %+v", out)
	}
	var cm struct{ Data map[string]string }
	var tmpl struct{ Spec struct{ SystemPrompt string } }
	if err := yaml.Unmarshal(out[0].Body, &cm); err != nil {
		t.Fatal(err)
	}
	if err := yaml.Unmarshal(out[1].Body, &tmpl); err != nil {
		t.Fatal(err)
	}
	values := map[string]string{}
	for k, v := range cm.Data {
		values[WorkerConfigMapName("review")+"/"+k] = v
	}
	for name, text := range in.Prompts {
		values[PromptConfigMapName(name)+"/"+PromptKey] = prompt.TrimValue(text)
	}
	include := regexp.MustCompile(`\{\{include "([^"]+)"\}\}`)
	got := include.ReplaceAllStringFunc(tmpl.Spec.SystemPrompt, func(m string) string {
		v, ok := values[include.FindStringSubmatch(m)[1]]
		if !ok {
			t.Errorf("include %s has no generated value", m)
		}
		return v
	})
	if got != r.Text {
		t.Errorf("expanded systemPrompt:\n%q\nwant rendered text:\n%q", got, r.Text)
	}
}
