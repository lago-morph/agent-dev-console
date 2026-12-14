package main

import (
	"context"
	"maps"
	"net/http"
	"slices"
	"sync"

	"sigs.k8s.io/yaml"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/authz"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
	"github.com/lago-morph/agent-dev-console/pkg/credentials"
	"github.com/lago-morph/agent-dev-console/pkg/inbound"
	"github.com/lago-morph/agent-dev-console/pkg/runtime"
)

// devAuthenticator is the Authenticator of --dev-fakes: every request is
// the admin "dev" and a login returns at once. Never used without the flag.
type devAuthenticator struct{}

var _ authz.Authenticator = devAuthenticator{}

var devPrincipal = core.Principal{Subject: "dev", Issuer: "dev", DisplayName: "Developer", Role: core.RoleAdmin}

func (devAuthenticator) BeginLogin(_ context.Context, _ http.ResponseWriter, returnTo string) (string, error) {
	return returnTo, nil
}

func (devAuthenticator) CompleteLogin(context.Context, http.ResponseWriter, *http.Request) (core.Principal, string, error) {
	return devPrincipal, "/", nil
}

func (devAuthenticator) Authenticate(context.Context, *http.Request) (core.Principal, error) {
	return devPrincipal, nil
}

func (devAuthenticator) Logout(context.Context, http.ResponseWriter, *http.Request) error { return nil }

// devCredentials is the CredentialStore of --dev-fakes: values in memory,
// lost on restart.
type devCredentials struct {
	mu     sync.Mutex
	values map[string]credentials.Value // by RemoteKey
}

var _ credentials.CredentialStore = (*devCredentials)(nil)

func newDevCredentials() *devCredentials {
	return &devCredentials{values: map[string]credentials.Value{}}
}

func (d *devCredentials) Put(_ context.Context, c credentials.CredentialRef, v credentials.Value) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.values[c.RemoteKey] = maps.Clone(v)
	return nil
}

func (d *devCredentials) Display(_ context.Context, c credentials.CredentialRef) (credentials.Value, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	v, ok := d.values[c.RemoteKey]
	if !ok {
		return nil, &errs.NotFoundError{Ref: core.ObjectRef{Kind: core.KindCredential, Name: c.Name}}
	}
	return maps.Clone(v), nil
}

func (d *devCredentials) Delete(_ context.Context, c credentials.CredentialRef) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.values, c.RemoteKey)
	return nil
}

func (d *devCredentials) WriteSystemValue(_ context.Context, remoteKey, property string, v []byte, _ map[string]string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.values[remoteKey] = credentials.Value{property: slices.Clone(v)}
	return nil
}

func (d *devCredentials) DeleteSystemValue(_ context.Context, remoteKey string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.values, remoteKey)
	return nil
}

// devAdapter is the RuntimeAdapter of --dev-fakes: one placeholder
// ConfigMap per Runtime Agent and nothing else, so that saves exercise the
// generated-manifest commits without a runtime.
type devAdapter struct {
	runtimeNS string
	platform  runtime.TemplateSummary
}

var _ runtime.RuntimeAdapter = devAdapter{}

func (a devAdapter) Capabilities() runtime.Capabilities {
	return runtime.Capabilities{
		Name: "dev", MaxRuntimeAgentName: 63, Providers: []string{"anthropic"},
		SupportedInjection: []string{"bearer", "header", "basic", "query"}, CallerProtocol: "a2a",
		RequestForms: map[string]string{
			"async":          "SendMessage + configuration.returnImmediately: true",
			"sync":           "SendMessage",
			"sync-streaming": "SendStreamingMessage",
		},
	}
}

func (devAdapter) GenerateCredential(*v1alpha1.Credential, []string) ([]runtime.Manifest, error) {
	return nil, nil
}

func (devAdapter) GenerateModel(*v1alpha1.Model, runtime.SecretKeyRef) ([]runtime.Manifest, error) {
	return nil, nil
}

func (devAdapter) GeneratePrompt(*v1alpha1.Prompt) ([]runtime.Manifest, error) { return nil, nil }

func (devAdapter) GenerateConnection(runtime.ConnectionDesired) ([]runtime.Manifest, error) {
	return nil, nil
}

func (a devAdapter) GenerateWorker(_ context.Context, w runtime.WorkerDesired) ([]runtime.Manifest, error) {
	var out []runtime.Manifest
	for _, ra := range w.RuntimeAgents {
		body, err := yaml.Marshal(map[string]any{
			"apiVersion": "v1", "kind": "ConfigMap",
			"metadata": map[string]any{"name": "adc-dev-" + ra.Name, "namespace": a.runtimeNS},
			"data":     map[string]any{"worker": w.Worker, "model": ra.Model},
		})
		if err != nil {
			return nil, err
		}
		out = append(out, runtime.Manifest{APIVersion: "v1", Kind: "ConfigMap", Namespace: a.runtimeNS, Name: "adc-dev-" + ra.Name, Body: body})
	}
	return out, nil
}

func (devAdapter) GenerateEndpoint(runtime.EndpointDesired) ([]runtime.Manifest, error) {
	return nil, nil
}

func (devAdapter) GenerateInbound(inbound.RouteTable) ([]runtime.Manifest, error) { return nil, nil }

func (a devAdapter) PlatformTemplate() runtime.TemplateSummary { return a.platform }
