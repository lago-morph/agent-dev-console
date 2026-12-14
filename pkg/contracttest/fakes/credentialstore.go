package fakes

import (
	"context"
	"sync"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
	"github.com/lago-morph/agent-dev-console/pkg/credentials"
)

// CredentialStore is an in-memory credentials.CredentialStore. Values are
// kept per Credential id, like the Secret adc-push-<id> of the real store.
type CredentialStore struct {
	mu     sync.Mutex
	values map[string]credentials.Value
	system map[string]map[string]SystemValue
}

// SystemValue is one entry written with WriteSystemValue.
type SystemValue struct {
	Value  []byte
	Labels map[string]string
}

var _ credentials.CredentialStore = (*CredentialStore)(nil)

// NewCredentialStore returns an empty store.
func NewCredentialStore() *CredentialStore {
	return &CredentialStore{
		values: map[string]credentials.Value{},
		system: map[string]map[string]SystemValue{},
	}
}

// Put implements credentials.CredentialStore.
func (s *CredentialStore) Put(_ context.Context, c credentials.CredentialRef, v credentials.Value) error {
	switch v1alpha1.CredentialType(c.Type) {
	case v1alpha1.CredentialTypeAPIKey, v1alpha1.CredentialTypeBearerToken,
		v1alpha1.CredentialTypeWebhookSharedSecret, v1alpha1.CredentialTypeGeneric:
	default:
		return &errs.ValidationError{Fields: []errs.FieldError{{Path: "type", Message: "unknown Credential type"}}}
	}
	// Every type has the one key "value" (docs/05 §3.1).
	if _, ok := v["value"]; !ok || len(v) != 1 {
		return &errs.ValidationError{Fields: []errs.FieldError{{Path: "value", Message: `the value must have exactly the key "value"`}}}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.values[c.ID] = copyValue(v)
	return nil
}

// Display implements credentials.CredentialStore.
func (s *CredentialStore) Display(_ context.Context, c credentials.CredentialRef) (credentials.Value, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.values[c.ID]
	if !ok {
		return nil, &errs.NotFoundError{Ref: core.ObjectRef{Kind: core.KindCredential, Name: c.Name}}
	}
	return copyValue(v), nil
}

// Delete implements credentials.CredentialStore.
func (s *CredentialStore) Delete(_ context.Context, c credentials.CredentialRef) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.values, c.ID)
	return nil
}

// WriteSystemValue implements credentials.CredentialStore.
func (s *CredentialStore) WriteSystemValue(_ context.Context, remoteKey, property string, v []byte, labels map[string]string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.system[remoteKey] == nil {
		s.system[remoteKey] = map[string]SystemValue{}
	}
	if _, ok := s.system[remoteKey][property]; ok {
		return nil // create-only: the stored value is kept
	}
	l := make(map[string]string, len(labels))
	for k, val := range labels {
		l[k] = val
	}
	s.system[remoteKey][property] = SystemValue{Value: append([]byte(nil), v...), Labels: l}
	return nil
}

// DeleteSystemValue implements credentials.CredentialStore.
func (s *CredentialStore) DeleteSystemValue(_ context.Context, remoteKey string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.system, remoteKey)
	return nil
}

// SystemValue returns what WriteSystemValue stored under (remoteKey,
// property). The interface has no read method for it; tests use this.
func (s *CredentialStore) SystemValue(remoteKey, property string) (SystemValue, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.system[remoteKey][property]
	return v, ok
}

func copyValue(v credentials.Value) credentials.Value {
	out := make(credentials.Value, len(v))
	for k, b := range v {
		out[k] = append([]byte(nil), b...)
	}
	return out
}
