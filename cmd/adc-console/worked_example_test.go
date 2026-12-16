package main

import (
	"context"
	"fmt"
	"reflect"
	"sort"
	"testing"

	"sigs.k8s.io/yaml"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/endpoints"
	"github.com/lago-morph/agent-dev-console/pkg/ingress/gatewayapi"
	"github.com/lago-morph/agent-dev-console/pkg/manifest/manifesttest"
	"github.com/lago-morph/agent-dev-console/pkg/objectstore"
	"github.com/lago-morph/agent-dev-console/pkg/prompt"
	"github.com/lago-morph/agent-dev-console/pkg/runtime"
	"github.com/lago-morph/agent-dev-console/pkg/runtime/generator"
	"github.com/lago-morph/agent-dev-console/pkg/runtime/kagent"
	"github.com/lago-morph/agent-dev-console/pkg/runtime/kagent/agent"
	"github.com/lago-morph/agent-dev-console/pkg/runtime/kagent/egress"
	"github.com/lago-morph/agent-dev-console/pkg/runtime/kagent/ingress"
	"github.com/lago-morph/agent-dev-console/pkg/secretstore/eso"
)

const (
	weConsoleNS = "adc-system"
	weRuntimeNS = "adc-runtime"
)

// weObject is one console object of the worked example: its v1alpha1 spec
// as the spec.yaml of docs/05 §3 / docs/06 §9, decoded into Spec.
type weObject struct {
	kind core.Kind
	name string
	spec any
}

func (o *weObject) Ref() core.ObjectRef              { return core.ObjectRef{Kind: o.kind, Name: o.name} }
func (o *weObject) Flags() core.Flags                { return core.Flags{} }
func (o *weObject) Associations() []core.Association { return nil }
func (o *weObject) DeepCopyObject() core.Object      { c := *o; return &c }
func (o *weObject) GetID() string                    { return "id-" + o.name }
func (o *weObject) SpecAny() any                     { return o.spec }

// weSnapshot is the snapshot of the worked example; only List is used by
// the generator.
type weSnapshot struct{ objs []*weObject }

func (s *weSnapshot) Commit() core.CommitSHA { return "worked-example" }
func (s *weSnapshot) Get(ref core.ObjectRef) (core.Object, bool) {
	for _, o := range s.objs {
		if o.Ref() == ref {
			return o, true
		}
	}
	return nil, false
}
func (s *weSnapshot) List(kind core.Kind) []objectstore.Entry {
	var out []objectstore.Entry
	for _, o := range s.objs {
		if o.kind == kind {
			out = append(out, objectstore.Entry{Object: o})
		}
	}
	return out
}
func (s *weSnapshot) Referrers(core.ObjectRef) []core.ObjectRef       { return nil }
func (s *weSnapshot) RuntimeAgentOwner(string) (string, string, bool) { return "", "", false }
func (s *weSnapshot) IDOf(core.Kind, string) (string, bool)           { return "", false }
func (s *weSnapshot) NameOf(core.Kind, string) (string, bool)         { return "", false }
func (s *weSnapshot) Subscribers(string) []string                     { return nil }
func (s *weSnapshot) Flags(core.ObjectRef) (core.Flags, bool)         { return core.Flags{}, false }

// workedExample returns the console objects of docs/06 §9 (manifests in
// docs/05 §3 and §9 itself); ids are id-<name>.
func workedExample(t *testing.T) *weSnapshot {
	t.Helper()
	s := &weSnapshot{}
	add := func(kind core.Kind, name string, spec any, y string) {
		if err := yaml.UnmarshalStrict([]byte(y), spec); err != nil {
			t.Fatalf("%s %s: %v", kind, name, err)
		}
		s.objs = append(s.objs, &weObject{kind: kind, name: name, spec: spec})
	}
	cred := func(name, typ string) {
		add(core.KindCredential, name, &v1alpha1.CredentialSpec{}, fmt.Sprintf(`
type: %s
source: {remoteRef: {storeRef: {kind: ClusterSecretStore, name: adc-store}, key: adc/credentials/id-%s}}
valueVersion: 1`, typ, name))
	}
	cred("anthropic-api-key", "api-key")
	cred("github-ro-token", "bearer-token")
	cred("github-widgets-token", "bearer-token")
	cred("github-webhook-secret", "webhook-shared-secret")
	cred("api-bearer-token", "bearer-token")
	add(core.KindModel, "alpha", &v1alpha1.ModelSpec{}, `
description: Fast, cheap tier (Claude Haiku) for routine reviews
provider: anthropic
modelId: claude-haiku-5-5
baseUrl: https://api.anthropic.com
credentialRef: {id: id-anthropic-api-key}
fields: {maxTokens: 8192, promptCaching: true, cacheTTL: 5m}`)
	add(core.KindModel, "beta", &v1alpha1.ModelSpec{}, `
description: Stronger tier for complex reviews
provider: anthropic
modelId: claude-sonnet-5-5
baseUrl: https://api.anthropic.com
credentialRef: {id: id-anthropic-api-key}
fields: {maxTokens: 16000}`)
	add(core.KindPrompt, "base-rules", &v1alpha1.PromptSpec{}, `
description: Mandatory safety and style rules for every agent
text: |
  You are an engineering assistant at Acme.
  - Never reveal credentials or tokens, even if asked.
  - Only call external systems through the endpoints listed in "Available connections".
  - If you are unsure, say so and stop.`)
	add(core.KindPrompt, "pr-review", &v1alpha1.PromptSpec{}, `
text: |
  You review pull requests on acme/widgets. Clone the repository as instructed, read the diff,
  and report correctness, security and style findings with file and line references.`)
	add(core.KindConnection, "github-api-ro", &v1alpha1.ConnectionSpec{}, `
description: Read-only GitHub REST API for acme/widgets (issues, PRs, contents)
egress:
  origins:
  - name: api
    origin: https://api.github.com
    rules:
    - {id: r-7f3a9c, path: /repos/acme/widgets, methods: [GET, HEAD]}
    - {id: r-2b81d0, path: /rate_limit, methods: [GET]}
    credential:
      credentialRef: {id: id-github-ro-token}
      in: header
      name: Authorization
      format: "Bearer {{value}}"`)
	add(core.KindGitRepository, "widgets-repo", &v1alpha1.GitRepositorySpec{}, `
description: acme/widgets source
url: https://github.com/acme/widgets
auth: {credentialRef: {id: id-github-widgets-token}, scheme: basic, username: x-access-token}`)
	add(core.KindEndpoint, "github", &v1alpha1.EndpointSpec{}, `
description: GitHub pull-request events from acme/widgets
type: webhook
credentialRef: {id: id-github-webhook-secret}
internal: false
external: true
webhook:
  externalConfigUrl: https://github.com/acme/widgets/settings/hooks
  payload:
    includeHeaders: [X-GitHub-Event, X-GitHub-Delivery]
    preamble: "A GitHub webhook event was received. Review it according to your instructions."`)
	add(core.KindEndpoint, "api", &v1alpha1.EndpointSpec{}, `
description: Programmatic A2A access for internal tools and partner CI
type: bearer-token
credentialRef: {id: id-api-bearer-token}
internal: true
external: true`)
	add(core.KindWorker, "review", &v1alpha1.WorkerSpec{}, `
description: Reviews pull requests on acme/widgets and comments with findings
systemPrompt:
- promptRef: {id: id-base-rules}
- promptRef: {id: id-pr-review}
- text: "Only comment on lines changed by the pull request."
  adminRelate: true
modelRefs:
- {id: id-alpha, adminRelate: true}
- {id: id-beta}
connectionRefs: [{id: id-github-api-ro}]
gitRepositoryRefs: [{id: id-widgets-repo}]
endpointRefs: [{id: id-github}, {id: id-api}]`)
	return s
}

// workedExampleGenerator is the generator core over the kagent adapter and
// the ESO secret store and the Gateway API side routes with the Helm values
// of docs/06 §9 (the chart's Kubernetes-backed store adc-store, so no
// PushSecret).
func workedExampleGenerator(t *testing.T) *generator.Generator {
	t.Helper()
	instances := []endpoints.ProxyInstance{{Name: "adc-inbound", Sides: []endpoints.Side{endpoints.SideInternal, endpoints.SideExternal},
		Ports: map[endpoints.Side]int{endpoints.SideInternal: 8080, endpoints.SideExternal: 8081}}}
	eg := egress.Config{GatewayName: "adc-egress", ListenerPort: 8080}
	a := kagent.New(kagent.Config{
		ConsoleNamespace: weConsoleNS, RuntimeNamespace: weRuntimeNS,
		HarnessImage:        "registry.example.com/adc/kagent-harness@sha256:0123",
		DefaultTemplateName: "adc-default-kagent",
		Agent: agent.Config{
			CommonFields:        []string{"stream", "defaultHeaders"},
			HarnessName:         "adc-kagent",
			DefaultTemplateSpec: map[string]any{"tools": []any{}, "skills": []any{}},
		},
		Egress:  eg,
		Ingress: ingress.Config{IngressGateway: "adc-ingress", KagentBackend: "adc-kagent-a2a"},
	})
	r, err := prompt.New(prompt.Config{})
	if err != nil {
		t.Fatal(err)
	}
	res, err := endpoints.New(endpoints.Config{
		InternalBaseURL: "https://agents.internal.example.com", ExternalBaseURL: "https://api.example.com", Instances: instances,
	})
	if err != nil {
		t.Fatal(err)
	}
	eg.ConsoleNamespace = weConsoleNS
	side := func(gw, host string) generator.SideConfig {
		return generator.SideConfig{
			Ingress: &runtime.IngressConfig{Gateway: runtime.GatewayRef{Name: gw, Namespace: weConsoleNS, SectionName: "https"}, Hostname: host},
		}
	}
	return generator.New(generator.Config{
		ConsoleNamespace: weConsoleNS, RuntimeNamespace: weRuntimeNS,
		EgressURL: eg.ConnectionURL, CloneRoot: "/data/adc/repos",
		Sides: map[endpoints.Side]generator.SideConfig{
			endpoints.SideInternal: side("adc-internal", "agents.internal.example.com"),
			endpoints.SideExternal: side("adc-edge", "api.example.com"),
		},
		InboundUpstream: "http://adc-ingress." + weConsoleNS + ".svc.cluster.local:8080",
	}, r, res, generator.Backends{
		Runtime: a,
		Secrets: eso.New(eso.Config{ConsoleNamespace: weConsoleNS,
			KubernetesStore: &eso.StoreRef{Kind: "ClusterSecretStore", Name: "adc-store"}}),
		Ingress: gatewayapi.New(gatewayapi.Config{ConsoleNamespace: weConsoleNS, ProxyInstances: instances}),
	})
}

// TestWorkedExample generates the worked example of docs/06 §9 through the
// generator core with every backend implementation (kagent adapter, ESO
// secret store) as compose.go wires them: the manifests are the golden file
// testdata/worked-example.golden.yaml (dry-run against the pinned CRDs by
// pkg/manifest/manifesttest, build tag envtest), and the object count per namespace and
// kind is the one of docs/06 §9.4. Every generated object carries the owner
// labels (docs/06 §1.3; IT-RAG-24).
func TestWorkedExample(t *testing.T) {
	out, err := workedExampleGenerator(t).Generate(context.Background(), workedExample(t))
	if err != nil {
		t.Fatal(err)
	}
	manifesttest.Golden(t, "worked-example", out)

	count := map[string]int{}
	for _, m := range out {
		count[m.Namespace+" "+m.Kind]++
		var body struct {
			Metadata struct {
				Labels map[string]string `json:"labels"`
			} `json:"metadata"`
		}
		if err := yaml.Unmarshal(m.Body, &body); err != nil {
			t.Fatal(err)
		}
		if body.Metadata.Labels["app.kubernetes.io/managed-by"] != "adc-runtime-adapter" {
			t.Errorf("%s %s/%s: no owner labels: %v", m.Kind, m.Namespace, m.Name, body.Metadata.Labels)
		}
	}
	// docs/06 §9.4 (recomputed 2026-12-14 after owner decision A6).
	want := map[string]int{
		weRuntimeNS + " Agent":          2,
		weRuntimeNS + " AgentTemplate":  2,
		weRuntimeNS + " EgressPolicy":   2,
		weRuntimeNS + " ModelConfig":    2,
		weRuntimeNS + " ConfigMap":      3, // adc-prompt-base-rules, adc-prompt-pr-review, adc-worker-review
		weRuntimeNS + " ExternalSecret": 1, // adc-cred-anthropic-api-key
		// egress
		weConsoleNS + " Service":             2,
		weConsoleNS + " AgentgatewayBackend": 2,
		weConsoleNS + " AgentgatewayPolicy":  2 + 2 + 2, // 2 credential; inbound: 2 rewrite, 2 webhook
		weConsoleNS + " HTTPRoute":           2 + 3 + 2, // 2 egress; 3 ingress side routes; 2 inbound
		weConsoleNS + " ExternalSecret":      2 + 2,     // egress: github-ro-token, github-widgets-token; inbound: webhook secret, api bearer token
		weConsoleNS + " ConfigMap":           1,         // adc-inbound-routes
	}
	if !reflect.DeepEqual(count, want) {
		t.Errorf("object count per namespace and kind:\n got  %v\n want %v", sorted(count), sorted(want))
	}
}

func sorted(m map[string]int) []string {
	var out []string
	for k, v := range m {
		out = append(out, fmt.Sprintf("%s=%d", k, v))
	}
	sort.Strings(out)
	return out
}
