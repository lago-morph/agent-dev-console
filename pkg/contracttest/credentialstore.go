package contracttest

import (
	"bytes"
	"context"
	"testing"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
	"github.com/lago-morph/agent-dev-console/pkg/credentials"
)

// CredentialStore is the contract suite of credentials.CredentialStore
// (docs/04 §4.2.6). newStore returns an empty store for one test.
//
// Not covered: *errs.UnavailableError (needs a failing dependency), and how a
// changed value reaches a store outside Kubernetes (docs/09 A-59, A-60).
func CredentialStore(t *testing.T, newStore func(t *testing.T) credentials.CredentialStore) {
	ctx := context.Background()
	ref := func(id, name string, typ v1alpha1.CredentialType) credentials.CredentialRef {
		return credentials.CredentialRef{
			ID: id, Name: name, Type: string(typ),
			StoreRef:  v1alpha1.SecretStoreRef{Kind: "ClusterSecretStore", Name: "adc-store"},
			RemoteKey: "adc/credentials/" + id,
		}
	}
	const idA, idB = "11111111-1111-4111-8111-111111111111", "22222222-2222-4222-8222-222222222222"
	value := func(s string) credentials.Value { return credentials.Value{"value": []byte(s)} }
	display := func(t *testing.T, s credentials.CredentialStore, c credentials.CredentialRef) string {
		t.Helper()
		v, err := s.Display(ctx, c)
		if err != nil {
			t.Fatalf("Display: %v", err)
		}
		if len(v) != 1 || v["value"] == nil {
			t.Fatalf(`Display returned keys %v, want exactly "value"`, keys(v))
		}
		return string(v["value"])
	}

	t.Run("PutThenDisplay", func(t *testing.T) {
		// Every Credential type has the one key "value" (docs/05 §3.1).
		for _, typ := range []v1alpha1.CredentialType{
			v1alpha1.CredentialTypeAPIKey, v1alpha1.CredentialTypeBearerToken,
			v1alpha1.CredentialTypeWebhookSharedSecret, v1alpha1.CredentialTypeGeneric,
		} {
			s := newStore(t)
			c := ref(idA, "cred-a", typ)
			if err := s.Put(ctx, c, value("v1")); err != nil {
				t.Fatalf("Put(%s): %v", typ, err)
			}
			if got := display(t, s, c); got != "v1" {
				t.Errorf("Display(%s) = %q, want %q", typ, got, "v1")
			}
		}
	})

	t.Run("PutReplacesTheValue", func(t *testing.T) {
		s := newStore(t)
		c := ref(idA, "cred-a", v1alpha1.CredentialTypeGeneric)
		for _, v := range []string{"v1", "v2"} {
			if err := s.Put(ctx, c, value(v)); err != nil {
				t.Fatalf("Put: %v", err)
			}
		}
		if got := display(t, s, c); got != "v2" {
			t.Errorf("Display = %q, want the last value %q", got, "v2")
		}
	})

	t.Run("ValueIsStoredAsGiven", func(t *testing.T) {
		// The value is injected exactly as stored (docs/05 §3.1): no trimming,
		// no encoding.
		s := newStore(t)
		c := ref(idA, "cred-a", v1alpha1.CredentialTypeGeneric)
		raw := []byte(" line1\nline2\x00\xff ")
		if err := s.Put(ctx, c, credentials.Value{"value": raw}); err != nil {
			t.Fatalf("Put: %v", err)
		}
		v, err := s.Display(ctx, c)
		if err != nil {
			t.Fatalf("Display: %v", err)
		}
		if !bytes.Equal(v["value"], raw) {
			t.Errorf("Display = %q, want %q", v["value"], raw)
		}
	})

	t.Run("ValuesAreKeptPerID", func(t *testing.T) {
		// The value belongs to the stable id (Secret adc-push-<id>), not to
		// the name, which may change (DM-INV-43).
		s := newStore(t)
		a, b := ref(idA, "cred-a", v1alpha1.CredentialTypeGeneric), ref(idB, "cred-b", v1alpha1.CredentialTypeGeneric)
		if err := s.Put(ctx, a, value("a")); err != nil {
			t.Fatalf("Put: %v", err)
		}
		if err := s.Put(ctx, b, value("b")); err != nil {
			t.Fatalf("Put: %v", err)
		}
		renamed := a
		renamed.Name = "cred-renamed"
		if got := display(t, s, renamed); got != "a" {
			t.Errorf("Display after rename = %q, want %q", got, "a")
		}
		if got := display(t, s, b); got != "b" {
			t.Errorf("Display(b) = %q, want %q", got, "b")
		}
	})

	t.Run("DisplayWithoutValue", func(t *testing.T) {
		s := newStore(t)
		_, err := s.Display(ctx, ref(idA, "cred-a", v1alpha1.CredentialTypeGeneric))
		requireErr[*errs.NotFoundError](t, err)
	})

	t.Run("PutRejectsWrongKeys", func(t *testing.T) {
		// "v has exactly the keys required by c.Type": the one key "value".
		for name, v := range map[string]credentials.Value{
			"no key":        {},
			"other key":     {"password": []byte("x")},
			"extra key":     {"value": []byte("x"), "username": []byte("y")},
			"nil value map": nil,
		} {
			s := newStore(t)
			c := ref(idA, "cred-a", v1alpha1.CredentialTypeGeneric)
			requireErr[*errs.ValidationError](t, s.Put(ctx, c, v))
			if _, err := s.Display(ctx, c); err == nil {
				t.Errorf("%s: a value was stored by a rejected Put", name)
			}
		}
	})

	t.Run("PutRejectsUnknownType", func(t *testing.T) {
		s := newStore(t)
		c := ref(idA, "cred-a", "basic-auth") // withdrawn type (docs/05 §3.1)
		requireErr[*errs.ValidationError](t, s.Put(ctx, c, value("x")))
	})

	t.Run("Delete", func(t *testing.T) {
		s := newStore(t)
		a, b := ref(idA, "cred-a", v1alpha1.CredentialTypeGeneric), ref(idB, "cred-b", v1alpha1.CredentialTypeGeneric)
		for _, c := range []credentials.CredentialRef{a, b} {
			if err := s.Put(ctx, c, value("x")); err != nil {
				t.Fatalf("Put: %v", err)
			}
		}
		if err := s.Delete(ctx, a); err != nil {
			t.Fatalf("Delete: %v", err)
		}
		_, err := s.Display(ctx, a)
		requireErr[*errs.NotFoundError](t, err)
		if got := display(t, s, b); got != "x" {
			t.Errorf("Delete(a) changed b: Display(b) = %q", got)
		}
	})

	t.Run("DeleteIsIdempotent", func(t *testing.T) {
		s := newStore(t)
		c := ref(idA, "cred-a", v1alpha1.CredentialTypeGeneric)
		if err := s.Delete(ctx, c); err != nil {
			t.Errorf("Delete of a Credential without a value: %v", err)
		}
		if err := s.Put(ctx, c, value("x")); err != nil {
			t.Fatalf("Put: %v", err)
		}
		for i := 0; i < 2; i++ {
			if err := s.Delete(ctx, c); err != nil {
				t.Errorf("Delete #%d: %v", i+1, err)
			}
		}
	})

	t.Run("SystemValues", func(t *testing.T) {
		// Gateway tokens (Runtime Adapter generation only). The interface has
		// no read method, so only the calls themselves are checked.
		s := newStore(t)
		labels := map[string]string{"console.adc.dev/type": "gateway-token"}
		if err := s.WriteSystemValue(ctx, "adc/gateway-tokens/review-alpha", "token", []byte("t"), labels); err != nil {
			t.Fatalf("WriteSystemValue: %v", err)
		}
		if err := s.DeleteSystemValue(ctx, "adc/gateway-tokens/review-alpha"); err != nil {
			t.Fatalf("DeleteSystemValue: %v", err)
		}
		// Idempotent (provisional R0 decision, bead adc-mee).
		if err := s.DeleteSystemValue(ctx, "adc/gateway-tokens/review-alpha"); err != nil {
			t.Fatalf("second DeleteSystemValue: %v", err)
		}
	})
}

func keys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
