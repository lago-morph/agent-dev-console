package fakes

import (
	"sync"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/secretstore"
)

// CredentialInput is the recorded input of GenerateCredential.
type CredentialInput struct {
	Credential         *v1alpha1.Credential
	ConsumerNamespaces []string
}

// SecretStore is a fake secretstore.Generator, the stand-in for the ESO
// secret store in the generator and API tests. It records every call (Method
// "GenerateCredential", Input a CredentialInput) and returns the objects
// under their real names: ExternalSecret adc-cred-<name> per consumer
// namespace and, as if the configured store were outside Kubernetes, the
// PushSecret adc-push-<id> (docs/06 §3.1.1).
type SecretStore struct {
	mu    sync.Mutex
	calls []Call
}

var _ secretstore.Generator = (*SecretStore)(nil)

// NewSecretStore returns a fake secret store with no recorded calls.
func NewSecretStore() *SecretStore { return &SecretStore{} }

// Calls returns the calls made so far, in order.
func (s *SecretStore) Calls() []Call {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Call(nil), s.calls...)
}

// GenerateCredential implements secretstore.Generator.
func (s *SecretStore) GenerateCredential(c *v1alpha1.Credential, consumerNamespaces []string) ([]core.Manifest, error) {
	s.mu.Lock()
	s.calls = append(s.calls, Call{Method: "GenerateCredential", Input: CredentialInput{Credential: c, ConsumerNamespaces: consumerNamespaces}})
	s.mu.Unlock()
	out := []core.Manifest{manifest("external-secrets.io/v1alpha1", "PushSecret", ConsoleNamespace, "adc-push-"+c.Labels[v1alpha1.LabelID], nil)}
	for _, ns := range consumerNamespaces {
		out = append(out, manifest("external-secrets.io/v1", "ExternalSecret", ns, "adc-cred-"+c.Name, nil))
	}
	return out, nil
}
