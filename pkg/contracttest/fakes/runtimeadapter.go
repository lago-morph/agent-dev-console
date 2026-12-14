package fakes

import (
	"context"
	"sync"

	"sigs.k8s.io/yaml"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/inbound"
	"github.com/lago-morph/agent-dev-console/pkg/runtime"
)

// The namespaces and the API group of the fake adapter's own object kinds.
const (
	ConsoleNamespace = "adc-console"
	RuntimeNamespace = "adc-runtime"
	FakeAPIVersion   = "fake.adc.dev/v1"
)

// Call is one recorded call of a Generate method.
type Call struct {
	Method string // e.g. "GenerateWorker"
	Input  any    // the method's argument(s); GenerateCredential: CredentialInput
}

// CredentialInput is the recorded input of GenerateCredential.
type CredentialInput struct {
	Credential         *v1alpha1.Credential
	ConsumerNamespaces []string
}

// ModelInput is the recorded input of GenerateModel.
type ModelInput struct {
	Model      *v1alpha1.Model
	Credential runtime.SecretKeyRef
}

// RuntimeAdapter is a fake runtime.RuntimeAdapter for a runtime that does not
// exist. It records every Generate call (the neutral plan the generator core
// built) and returns small deterministic manifests: the runtime-neutral
// objects under their real names (ExternalSecret adc-cred-<name>, the side
// route adc-ep-<e>-<side>, ConfigMap adc-inbound-routes) and placeholder
// objects of FakeAPIVersion for the runtime's own kinds. It behaves as if the
// configured store were outside Kubernetes: GenerateCredential also returns
// the PushSecret adc-push-<id> (docs/06 §3.1.1).
type RuntimeAdapter struct {
	mu    sync.Mutex
	calls []Call
}

var _ runtime.RuntimeAdapter = (*RuntimeAdapter)(nil)

// NewRuntimeAdapter returns a fake adapter with no recorded calls.
func NewRuntimeAdapter() *RuntimeAdapter { return &RuntimeAdapter{} }

// Calls returns the Generate calls made so far, in order.
func (a *RuntimeAdapter) Calls() []Call {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]Call(nil), a.calls...)
}

func (a *RuntimeAdapter) record(method string, input any) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.calls = append(a.calls, Call{Method: method, Input: input})
}

// Capabilities implements runtime.RuntimeAdapter.
func (a *RuntimeAdapter) Capabilities() runtime.Capabilities {
	return runtime.Capabilities{
		Name:                "fake",
		MaxRuntimeAgentName: 63,
		Providers:           []string{"anthropic"},
		SupportedInjection:  []string{"bearer", "header", "basic"},
		CallerProtocol:      "a2a",
		RequestForms: map[string]string{
			"async":          "SendMessage + configuration.returnImmediately: true",
			"sync":           "SendMessage",
			"sync-streaming": "SendStreamingMessage",
		},
		InboundRewritePath: "/agents/" + RuntimeNamespace + "/<runtime-agent>",
	}
}

// PlatformTemplate implements runtime.RuntimeAdapter.
func (a *RuntimeAdapter) PlatformTemplate() runtime.TemplateSummary {
	return runtime.TemplateSummary{Harness: "fake-harness", HarnessImage: "fake.invalid/harness:0", Template: "fake-template"}
}

// GenerateCredential implements runtime.RuntimeAdapter.
func (a *RuntimeAdapter) GenerateCredential(c *v1alpha1.Credential, consumerNamespaces []string) ([]runtime.Manifest, error) {
	a.record("GenerateCredential", CredentialInput{Credential: c, ConsumerNamespaces: consumerNamespaces})
	out := []runtime.Manifest{manifest("external-secrets.io/v1alpha1", "PushSecret", ConsoleNamespace, "adc-push-"+c.Labels[v1alpha1.LabelID], nil)}
	for _, ns := range consumerNamespaces {
		out = append(out, manifest("external-secrets.io/v1", "ExternalSecret", ns, "adc-cred-"+c.Name, nil))
	}
	return out, nil
}

// GenerateModel implements runtime.RuntimeAdapter.
func (a *RuntimeAdapter) GenerateModel(m *v1alpha1.Model, cred runtime.SecretKeyRef) ([]runtime.Manifest, error) {
	a.record("GenerateModel", ModelInput{Model: m, Credential: cred})
	return []runtime.Manifest{manifest(FakeAPIVersion, "FakeModel", RuntimeNamespace, "adc-model-"+m.Name, nil)}, nil
}

// GeneratePrompt implements runtime.RuntimeAdapter.
func (a *RuntimeAdapter) GeneratePrompt(p *v1alpha1.Prompt) ([]runtime.Manifest, error) {
	a.record("GeneratePrompt", p)
	return []runtime.Manifest{manifest(FakeAPIVersion, "FakePrompt", RuntimeNamespace, "adc-prompt-"+p.Name, nil)}, nil
}

// GenerateConnection implements runtime.RuntimeAdapter.
func (a *RuntimeAdapter) GenerateConnection(c runtime.ConnectionDesired) ([]runtime.Manifest, error) {
	a.record("GenerateConnection", c)
	name := ""
	switch {
	case c.Connection != nil:
		name = c.Connection.Name
	case c.GitRepository != nil:
		name = c.GitRepository.Name
	}
	return []runtime.Manifest{manifest(FakeAPIVersion, "FakeEgress", ConsoleNamespace, name, nil)}, nil
}

// GenerateWorker implements runtime.RuntimeAdapter.
func (a *RuntimeAdapter) GenerateWorker(_ context.Context, w runtime.WorkerDesired) ([]runtime.Manifest, error) {
	a.record("GenerateWorker", w)
	var out []runtime.Manifest
	for _, ra := range w.RuntimeAgents {
		out = append(out, manifest(FakeAPIVersion, "FakeAgent", RuntimeNamespace, ra.Name, nil))
	}
	return out, nil
}

// GenerateEndpoint implements runtime.RuntimeAdapter.
func (a *RuntimeAdapter) GenerateEndpoint(e runtime.EndpointDesired) ([]runtime.Manifest, error) {
	a.record("GenerateEndpoint", e)
	var out []runtime.Manifest
	for _, side := range e.Sides {
		if side.Ingress == nil {
			continue
		}
		out = append(out, manifest("gateway.networking.k8s.io/v1", "HTTPRoute", ConsoleNamespace, "adc-ep-"+e.Endpoint+"-"+side.Side, nil))
	}
	return out, nil
}

// GenerateInbound implements runtime.RuntimeAdapter.
func (a *RuntimeAdapter) GenerateInbound(table inbound.RouteTable) ([]runtime.Manifest, error) {
	a.record("GenerateInbound", table)
	routes, err := yaml.Marshal(table)
	if err != nil {
		return nil, err
	}
	return []runtime.Manifest{manifest("v1", "ConfigMap", ConsoleNamespace, inbound.RouteTableConfigMap,
		map[string]any{"data": map[string]any{inbound.RouteTableKey: string(routes)}})}, nil
}

func manifest(apiVersion, kind, namespace, name string, extra map[string]any) runtime.Manifest {
	obj := map[string]any{
		"apiVersion": apiVersion,
		"kind":       kind,
		"metadata":   map[string]any{"name": name, "namespace": namespace},
	}
	for k, v := range extra {
		obj[k] = v
	}
	body, err := yaml.Marshal(obj)
	if err != nil {
		panic(err) // maps of strings always marshal
	}
	return runtime.Manifest{APIVersion: apiVersion, Kind: kind, Namespace: namespace, Name: name, Body: body}
}
