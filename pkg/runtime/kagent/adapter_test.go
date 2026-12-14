package kagent

import (
	"context"
	"errors"
	"reflect"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/inbound"
	"github.com/lago-morph/agent-dev-console/pkg/prompt"
	"github.com/lago-morph/agent-dev-console/pkg/runtime"
	"github.com/lago-morph/agent-dev-console/pkg/runtime/kagent/agent"
)

func testConfig() Config {
	return Config{
		ConsoleNamespace: "adc-system", RuntimeNamespace: "adc-runtime",
		HarnessImage:        "registry.example.com/adc/kagent-harness@sha256:0123",
		DefaultTemplateName: "adc-default-kagent",
		Agent:               agent.Config{HarnessName: "adc-kagent"},
	}
}

func TestCapabilities(t *testing.T) {
	c := New(testConfig(), nil).Capabilities()
	want := runtime.Capabilities{
		Name: "kagent", MaxRuntimeAgentName: 63, Providers: []string{"anthropic"},
		SupportedInjection: []string{"bearer", "header", "basic", "query"},
		CallerProtocol:     "a2a",
		RequestForms: map[string]string{
			"async":          "SendMessage with params.configuration.returnImmediately: true",
			"sync":           "SendMessage",
			"sync-streaming": "SendStreamingMessage",
		},
		InboundRewritePath: "/agents/adc-runtime/<runtime-agent>",
	}
	if !reflect.DeepEqual(c, want) {
		t.Errorf("Capabilities() = %+v\nwant %+v", c, want)
	}
}

func TestPlatformTemplate(t *testing.T) {
	got := New(testConfig(), nil).PlatformTemplate()
	want := runtime.TemplateSummary{Harness: "adc-kagent",
		HarnessImage: "registry.example.com/adc/kagent-harness@sha256:0123", Template: "adc-default-kagent"}
	if got != want {
		t.Errorf("PlatformTemplate() = %+v, want %+v", got, want)
	}
}

// fakePart stands for package egress / ingress: it returns one manifest
// named after the part, or its error.
type fakePart struct {
	name string
	err  error
	got  []runtime.WorkerDesired
}

func (f *fakePart) out() ([]core.Manifest, error) {
	if f.err != nil {
		return nil, f.err
	}
	return []core.Manifest{{APIVersion: "v1", Kind: "ConfigMap", Namespace: "ns", Name: f.name}}, nil
}
func (f *fakePart) Connection(runtime.ConnectionDesired) ([]core.Manifest, error) { return f.out() }
func (f *fakePart) Endpoint(runtime.EndpointDesired) ([]core.Manifest, error)     { return f.out() }
func (f *fakePart) Inbound(inbound.RouteTable) ([]core.Manifest, error)           { return f.out() }
func (f *fakePart) Worker(w runtime.WorkerDesired) ([]core.Manifest, error) {
	f.got = append(f.got, w)
	return f.out()
}

type fakeEgress struct{ *fakePart }

func (f fakeEgress) Worker(_ context.Context, w runtime.WorkerDesired) ([]core.Manifest, error) {
	return f.fakePart.Worker(w)
}

func TestGenerateWorkerComposes(t *testing.T) {
	a := New(testConfig(), nil)
	eg, in := &fakePart{name: "egress"}, &fakePart{name: "ingress"}
	a.egress, a.ingress = fakeEgress{eg}, in
	w := runtime.WorkerDesired{Worker: "review", RuntimeAgents: []runtime.RuntimeAgentDesired{{
		Name: "review-alpha", Model: "alpha",
		Prompt: prompt.Rendered{Segments: []prompt.Segment{{Source: prompt.SegmentSourcePrompt, Name: "base", Text: "Be brief.\n"}}, Text: "Be brief.\n"},
	}}}
	out, err := a.GenerateWorker(context.Background(), w)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, m := range out {
		names = append(names, m.Kind+"/"+m.Name)
	}
	want := []string{"ConfigMap/adc-worker-review", "AgentTemplate/review-alpha", "Agent/review-alpha", "ConfigMap/egress", "ConfigMap/ingress"}
	if !reflect.DeepEqual(names, want) {
		t.Errorf("GenerateWorker = %v, want %v", names, want)
	}
	if len(eg.got) != 1 || len(in.got) != 1 || !reflect.DeepEqual(eg.got[0], w) || !reflect.DeepEqual(in.got[0], w) {
		t.Error("egress and ingress did not get the WorkerDesired")
	}

	boom := errors.New("boom")
	a.ingress = &fakePart{name: "ingress", err: boom}
	if _, err := a.GenerateWorker(context.Background(), w); !errors.Is(err, boom) {
		t.Errorf("ingress error: got %v", err)
	}
}

func TestDelegation(t *testing.T) {
	a := New(testConfig(), nil)
	a.egress, a.ingress = fakeEgress{&fakePart{name: "egress"}}, &fakePart{name: "ingress"}
	for name, call := range map[string]func() ([]core.Manifest, error){
		"egress":  func() ([]core.Manifest, error) { return a.GenerateConnection(runtime.ConnectionDesired{}) },
		"ingress": func() ([]core.Manifest, error) { return a.GenerateEndpoint(runtime.EndpointDesired{}) },
	} {
		out, err := call()
		if err != nil || len(out) != 1 || out[0].Name != name {
			t.Errorf("%s: got %v, %v", name, out, err)
		}
	}
	if out, err := a.GenerateInbound(inbound.RouteTable{}); err != nil || out[0].Name != "ingress" {
		t.Errorf("GenerateInbound: got %v, %v", out, err)
	}
	// The namespaces reach package agent.
	out, err := a.GeneratePrompt(&v1alpha1.Prompt{ObjectMeta: metav1.ObjectMeta{Name: "base"}, Spec: v1alpha1.PromptSpec{Text: "x"}})
	if err != nil || len(out) != 1 || out[0].Namespace != "adc-runtime" {
		t.Errorf("GeneratePrompt: got %+v, %v", out, err)
	}
}
