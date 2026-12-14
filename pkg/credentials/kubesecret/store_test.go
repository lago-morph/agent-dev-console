package kubesecret

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/contracttest"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
	"github.com/lago-morph/agent-dev-console/pkg/credentials"
)

const (
	ns     = "adc-system"
	id     = "11111111-1111-4111-8111-111111111111"
	canary = "CANARY-echo-a-token-5f2c"
)

var secretsGVR = schema.GroupVersionResource{Version: "v1", Resource: "secrets"}

func ref() credentials.CredentialRef {
	return credentials.CredentialRef{
		ID: id, Name: "echo-a-token", Type: string(v1alpha1.CredentialTypeBearerToken),
		StoreRef:  v1alpha1.SecretStoreRef{Kind: "ClusterSecretStore", Name: "adc-store"},
		RemoteKey: "adc/credentials/" + id,
	}
}

func value(s string) credentials.Value { return credentials.Value{"value": []byte(s)} }

func getSecret(t *testing.T, cs *fake.Clientset, name string) *corev1.Secret {
	t.Helper()
	sec, err := cs.CoreV1().Secrets(ns).Get(context.Background(), name, metav1.GetOptions{})
	if err != nil {
		t.Fatalf("get Secret %s: %v", name, err)
	}
	return sec
}

// TestContract runs the F0 CredentialStore contract suite against the real
// store on the client-go fake clientset.
func TestContract(t *testing.T) {
	contracttest.CredentialStore(t, func(t *testing.T) credentials.CredentialStore {
		return New(fake.NewClientset(), ns)
	})
}

// TestPutWritesValueSecret: IT-SW-04 (Kubernetes part), IT-SW-06, IT-SW-24.
func TestPutWritesValueSecret(t *testing.T) {
	ctx := context.Background()
	cs := fake.NewClientset()
	s := New(cs, ns)
	if err := s.Put(ctx, ref(), value(canary)); err != nil {
		t.Fatalf("Put: %v", err)
	}
	sec := getSecret(t, cs, "adc-push-"+id)
	if got := sec.Labels["console.adc.dev/credential"]; got != id {
		t.Errorf("label console.adc.dev/credential = %q, want %q", got, id)
	}
	if sec.Type != corev1.SecretTypeOpaque {
		t.Errorf("type = %q, want Opaque", sec.Type)
	}
	if len(sec.Data) != 1 || string(sec.Data["value"]) != canary {
		t.Errorf("data keys = %v, want exactly value with the canary", keys(sec.Data))
	}

	// A new value (typed or from Generate, stored the same way) replaces it.
	generated := "whsec_" + strings.Repeat("A", 43) + "="
	if err := s.Put(ctx, ref(), value(generated)); err != nil {
		t.Fatalf("second Put: %v", err)
	}
	sec = getSecret(t, cs, "adc-push-"+id)
	if len(sec.Data) != 1 || string(sec.Data["value"]) != generated {
		t.Errorf("after second Put: data keys %v, value not replaced", keys(sec.Data))
	}

	// Only Secrets were touched: no PushSecret read or wait (IT-SW-06), no
	// other resource (docs/04 §7.5).
	for _, a := range cs.Actions() {
		if a.GetResource() != secretsGVR || a.GetNamespace() != ns {
			t.Errorf("unexpected action %s on %v in %q", a.GetVerb(), a.GetResource(), a.GetNamespace())
		}
		switch a.GetVerb() {
		case "get", "create", "update":
		default:
			t.Errorf("verb %q outside the console's RBAC (get/create/update/delete)", a.GetVerb())
		}
	}
}

// TestPutValidation: IT-SW-02 (type checks only, no size bound).
func TestPutValidation(t *testing.T) {
	ctx := context.Background()
	for name, tc := range map[string]struct {
		c credentials.CredentialRef
		v credentials.Value
	}{
		"api-key with username": {c: withType(ref(), v1alpha1.CredentialTypeAPIKey), v: credentials.Value{"value": []byte("x"), "username": []byte("u")}},
		"no id":                 {c: withID(ref(), ""), v: value("x")},
		"invalid id":            {c: withID(ref(), "Not/AName"), v: value("x")},
	} {
		cs := fake.NewClientset()
		err := New(cs, ns).Put(ctx, tc.c, tc.v)
		var ve *errs.ValidationError
		if !errors.As(err, &ve) {
			t.Errorf("%s: err = %v, want *ValidationError", name, err)
		}
		if n := len(cs.Actions()); n != 0 {
			t.Errorf("%s: %d API calls, want none", name, n)
		}
	}
	// No size bound: an empty value and a 65 537 B value are stored.
	for _, n := range []int{0, 65537} {
		s := New(fake.NewClientset(), ns)
		raw := make([]byte, n)
		if err := s.Put(ctx, ref(), credentials.Value{"value": raw}); err != nil {
			t.Errorf("Put of %d B: %v", n, err)
			continue
		}
		v, err := s.Display(ctx, ref())
		if err != nil || v["value"] == nil || len(v["value"]) != n {
			t.Errorf("Display after Put of %d B: len %d, err %v", n, len(v["value"]), err)
		}
	}
}

// TestDisplayReadsValueSecret: IT-SW-12.
func TestDisplayReadsValueSecret(t *testing.T) {
	ctx := context.Background()
	cs := fake.NewClientset(&corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "adc-push-" + id, Namespace: ns},
		Data:       map[string][]byte{"value": []byte(canary)},
	})
	s := New(cs, ns)
	v, err := s.Display(ctx, ref())
	if err != nil {
		t.Fatalf("Display: %v", err)
	}
	if string(v["value"]) != canary {
		t.Errorf("Display did not return the Secret's value")
	}
	for _, a := range cs.Actions() {
		if a.GetVerb() != "get" {
			t.Errorf("Display made a %s call; want reads only", a.GetVerb())
		}
	}
	// A Secret without the key "value" holds no value.
	other := withID(ref(), "22222222-2222-4222-8222-222222222222")
	if _, err := cs.CoreV1().Secrets(ns).Create(ctx, &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "adc-push-" + other.ID},
		Data:       map[string][]byte{"token": []byte("x")},
	}, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	var nf *errs.NotFoundError
	if _, err := s.Display(ctx, other); !errors.As(err, &nf) {
		t.Errorf("Display of a Secret without key value: err = %v, want *NotFoundError", err)
	}
}

// TestDeleteIsIdempotent: IT-SW-13 (Secret part).
func TestDeleteIsIdempotent(t *testing.T) {
	ctx := context.Background()
	cs := fake.NewClientset()
	s := New(cs, ns)
	if err := s.Put(ctx, ref(), value("x")); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := s.Delete(ctx, ref()); err != nil {
			t.Errorf("Delete #%d: %v", i+1, err)
		}
	}
	if _, err := cs.CoreV1().Secrets(ns).Get(ctx, "adc-push-"+id, metav1.GetOptions{}); !apierrors.IsNotFound(err) {
		t.Errorf("Secret still there after Delete: %v", err)
	}
}

// TestSystemValues: IT-SW-21; the Secret name and layout the Runtime Adapter
// relies on for gateway tokens (docs/06 §2.4 item 1).
func TestSystemValues(t *testing.T) {
	ctx := context.Background()
	cs := fake.NewClientset()
	s := New(cs, ns)
	const key = "adc/gateway-tokens/review-alpha"
	labels := map[string]string{"console.adc.dev/type": "gateway-token"}
	// Create-only (bead adc-xq7.5): the second write keeps the first value.
	for i, v := range []string{canary, "second-value"} {
		if err := s.WriteSystemValue(ctx, key, "token", []byte(v), labels); err != nil {
			t.Fatalf("WriteSystemValue #%d: %v", i+1, err)
		}
	}
	name := credentials.SystemSecretName(key)
	if name != "adc-sys-adc-gateway-tokens-review-alpha" {
		t.Errorf("SystemSecretName = %q", name)
	}
	sec := getSecret(t, cs, name)
	if sec.Labels["console.adc.dev/type"] != "gateway-token" {
		t.Errorf("labels = %v, want console.adc.dev/type=gateway-token", sec.Labels)
	}
	if len(sec.Data) != 1 || string(sec.Data["token"]) != canary {
		t.Errorf("data keys = %v, want exactly token", keys(sec.Data))
	}
	// Not displayable as a Credential: it is not an adc-push-<id> Secret.
	for i := 0; i < 2; i++ {
		if err := s.DeleteSystemValue(ctx, key); err != nil {
			t.Errorf("DeleteSystemValue #%d: %v", i+1, err)
		}
	}
	if _, err := cs.CoreV1().Secrets(ns).Get(ctx, name, metav1.GetOptions{}); !apierrors.IsNotFound(err) {
		t.Errorf("system Secret still there: %v", err)
	}
	var ve *errs.ValidationError
	if err := s.WriteSystemValue(ctx, key, "no/slash", []byte("x"), nil); !errors.As(err, &ve) {
		t.Errorf("invalid property: err = %v, want *ValidationError", err)
	}
}

// TestPutRetriesOnConflict: a concurrent writer between get and update.
func TestPutRetriesOnConflict(t *testing.T) {
	ctx := context.Background()
	cs := fake.NewClientset()
	s := New(cs, ns)
	if err := s.Put(ctx, ref(), value("v1")); err != nil {
		t.Fatal(err)
	}
	conflicts := 1
	cs.PrependReactor("update", "secrets", func(k8stesting.Action) (bool, runtime.Object, error) {
		if conflicts > 0 {
			conflicts--
			return true, nil, apierrors.NewConflict(secretsGVR.GroupResource(), "adc-push-"+id, errors.New("changed"))
		}
		return false, nil, nil
	})
	if err := s.Put(ctx, ref(), value("v2")); err != nil {
		t.Fatalf("Put after a conflict: %v", err)
	}
	if got := string(getSecret(t, cs, "adc-push-"+id).Data["value"]); got != "v2" {
		t.Errorf("value = %q, want v2", got)
	}
}

// TestKubernetesErrorsAreUnavailable: IT-SW-14 (error mapping; the stopped
// API server itself is adc-pyd.2), and an expired deadline is a
// *TimeoutError (docs/04 §4.1).
func TestKubernetesErrorsAreUnavailable(t *testing.T) {
	for name, apiErr := range map[string]error{
		"unavailable": apierrors.NewServiceUnavailable("down"),
		"forbidden":   apierrors.NewForbidden(secretsGVR.GroupResource(), "x", errors.New("rbac")),
		"transport":   fmt.Errorf("dial tcp: connection refused"),
	} {
		cs := fake.NewClientset()
		cs.PrependReactor("*", "secrets", func(k8stesting.Action) (bool, runtime.Object, error) {
			return true, nil, apiErr
		})
		s := New(cs, ns)
		ctx := context.Background()
		for op, err := range allOps(ctx, s) {
			var ue *errs.UnavailableError
			if !errors.As(err, &ue) || ue.Dependency != errs.DependencyKubernetes {
				t.Errorf("%s %s: err = %v, want *UnavailableError{kubernetes}", name, op, err)
			}
		}
	}

	cs := fake.NewClientset()
	cs.PrependReactor("*", "secrets", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, context.DeadlineExceeded
	})
	ctx, cancel := context.WithTimeout(context.Background(), time.Nanosecond)
	defer cancel()
	<-ctx.Done()
	for op, err := range allOps(ctx, New(cs, ns)) {
		var te *errs.TimeoutError
		if !errors.As(err, &te) {
			t.Errorf("deadline %s: err = %v, want *TimeoutError", op, err)
		}
	}
}

// TestNoValueInErrorsOrMetadata: IT-SW-15 (canary in errors, labels,
// annotations; the store writes no Events or ConfigMaps).
func TestNoValueInErrorsOrMetadata(t *testing.T) {
	ctx := context.Background()
	cs := fake.NewClientset()
	s := New(cs, ns)
	if err := s.Put(ctx, ref(), value(canary)); err != nil {
		t.Fatal(err)
	}
	if err := s.WriteSystemValue(ctx, "adc/gateway-tokens/a", "token", []byte(canary), nil); err != nil {
		t.Fatal(err)
	}
	list, err := cs.CoreV1().Secrets(ns).List(ctx, metav1.ListOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, sec := range list.Items {
		for k, v := range sec.Labels {
			if strings.Contains(k+v, canary) {
				t.Errorf("Secret %s: canary in a label", sec.Name)
			}
		}
		for k, v := range sec.Annotations {
			if strings.Contains(k+v, canary) {
				t.Errorf("Secret %s: canary in an annotation", sec.Name)
			}
		}
	}

	// API errors that echo the request never reach the returned error.
	cs.PrependReactor("*", "secrets", func(a k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewInvalid(schema.GroupKind{Kind: "Secret"}, "x", nil)
	})
	cs.PrependReactor("update", "secrets", func(a k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, fmt.Errorf("rejected %s", a.(k8stesting.UpdateAction).GetObject().(*corev1.Secret).Data["value"])
	})
	for op, err := range allOps(ctx, s) {
		if err == nil {
			t.Errorf("%s: no error", op)
		} else if strings.Contains(err.Error(), canary) {
			t.Errorf("%s: canary in error %q", op, err)
		}
	}
	if err := s.Put(ctx, ref(), value(canary)); err == nil || strings.Contains(err.Error(), canary) {
		t.Errorf("Put: err = %v, want an error without the canary", err)
	}
}

func allOps(ctx context.Context, s *Store) map[string]error {
	_, displayErr := s.Display(ctx, ref())
	return map[string]error{
		"Put":               s.Put(ctx, ref(), value(canary)),
		"Display":           displayErr,
		"Delete":            s.Delete(ctx, ref()),
		"WriteSystemValue":  s.WriteSystemValue(ctx, "adc/gateway-tokens/a", "token", []byte(canary), nil),
		"DeleteSystemValue": s.DeleteSystemValue(ctx, "adc/gateway-tokens/a"),
	}
}

func withType(c credentials.CredentialRef, typ v1alpha1.CredentialType) credentials.CredentialRef {
	c.Type = string(typ)
	return c
}

func withID(c credentials.CredentialRef, id string) credentials.CredentialRef {
	c.ID = id
	return c
}

func keys(m map[string][]byte) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
