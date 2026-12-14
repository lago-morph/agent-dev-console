//go:build envtest

package kubesecret

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	ctrlenvtest "sigs.k8s.io/controller-runtime/pkg/envtest"

	"github.com/lago-morph/agent-dev-console/pkg/contracttest"
	"github.com/lago-morph/agent-dev-console/pkg/contracttest/envtest"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
	"github.com/lago-morph/agent-dev-console/pkg/credentials"
)

// The golden / envtest stage of the CredentialStore (docs/10 §3, §5 C12):
// the store against a real API server (kube-apiserver and etcd of the pinned
// envtest release). Run with `make golden`.

// newNamespace creates an empty namespace on the API server, so each store
// starts empty.
func newNamespace(t *testing.T, cs kubernetes.Interface) string {
	t.Helper()
	n, err := cs.CoreV1().Namespaces().Create(context.Background(),
		&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{GenerateName: "adc-cred-"}}, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("create namespace: %v", err)
	}
	return n.Name
}

// TestEnvtestContract runs the F0 CredentialStore contract suite against the
// store on an envtest API server (one namespace per store), then the IT-SW
// rows whose Kubernetes part needs a real API server: IT-SW-04, -12, -13,
// -21, -24.
func TestEnvtestContract(t *testing.T) {
	cs, err := kubernetes.NewForConfig(envtest.Start(t))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	contracttest.CredentialStore(t, func(t *testing.T) credentials.CredentialStore {
		return New(cs, newNamespace(t, cs))
	})

	get := func(t *testing.T, ns, name string) *corev1.Secret {
		t.Helper()
		sec, err := cs.CoreV1().Secrets(ns).Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			t.Fatalf("get Secret %s: %v", name, err)
		}
		return sec
	}

	// IT-SW-04 (Kubernetes part), IT-SW-12, IT-SW-24: a typed value and a
	// generated value are stored the same way in adc-push-<cred-id>; Display
	// reads exactly that; no value in labels, annotations or Events.
	t.Run("IT-SW-04-12-24", func(t *testing.T) {
		ns := newNamespace(t, cs)
		s := New(cs, ns)
		if _, err := s.Display(ctx, ref()); !isErr[*errs.NotFoundError](err) {
			t.Fatalf("Display before a value: err = %v, want *NotFoundError", err)
		}
		generated := "whsec_" + strings.Repeat("A", 43) + "="
		for _, v := range []string{canary, generated} {
			if err := s.Put(ctx, ref(), value(v)); err != nil {
				t.Fatalf("Put: %v", err)
			}
			sec := get(t, ns, "adc-push-"+id)
			if sec.Type != corev1.SecretTypeOpaque || sec.Labels["console.adc.dev/credential"] != id {
				t.Errorf("Secret type %q labels %v, want Opaque with console.adc.dev/credential=%s", sec.Type, sec.Labels, id)
			}
			if len(sec.Data) != 1 || string(sec.Data["value"]) != v {
				t.Errorf("data keys = %v, want exactly value with the value put", keys(sec.Data))
			}
			for k, a := range sec.Annotations {
				if strings.Contains(k+a, canary) {
					t.Errorf("canary in annotation %s", k)
				}
			}
			got, err := s.Display(ctx, ref())
			if err != nil || len(got) != 1 || string(got["value"]) != v {
				t.Errorf("Display: err %v, keys %v; want exactly the stored value", err, keys(got))
			}
		}
		events, err := cs.CoreV1().Events(ns).List(ctx, metav1.ListOptions{})
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range events.Items {
			if strings.Contains(e.Message, canary) {
				t.Errorf("canary in Event %s", e.Name)
			}
		}
	})

	// IT-SW-13: Delete twice, and Delete of a never-written value: nil, and
	// the Secret is gone.
	t.Run("IT-SW-13", func(t *testing.T) {
		ns := newNamespace(t, cs)
		s := New(cs, ns)
		if err := s.Delete(ctx, withID(ref(), "33333333-3333-4333-8333-333333333333")); err != nil {
			t.Errorf("Delete of a never-written value: %v", err)
		}
		if err := s.Put(ctx, ref(), value(canary)); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 2; i++ {
			if err := s.Delete(ctx, ref()); err != nil {
				t.Errorf("Delete #%d: %v", i+1, err)
			}
		}
		if _, err := cs.CoreV1().Secrets(ns).Get(ctx, "adc-push-"+id, metav1.GetOptions{}); !apierrors.IsNotFound(err) {
			t.Errorf("Secret adc-push-%s still there: %v", id, err)
		}
	})

	// IT-SW-21: a system value written twice is stored with its system
	// label, is not displayable as a Credential, and its delete is
	// idempotent. (Whether a second write replaces the value is the unit
	// test's: adc-xq7.5.)
	t.Run("IT-SW-21", func(t *testing.T) {
		ns := newNamespace(t, cs)
		s := New(cs, ns)
		const key = "adc/gateway-tokens/review-alpha"
		labels := map[string]string{"console.adc.dev/type": "gateway-token"}
		for i := 0; i < 2; i++ {
			if err := s.WriteSystemValue(ctx, key, "token", []byte(canary), labels); err != nil {
				t.Fatalf("WriteSystemValue: %v", err)
			}
		}
		sec := get(t, ns, credentials.SystemSecretName(key))
		if sec.Labels["console.adc.dev/type"] != "gateway-token" {
			t.Errorf("labels = %v, want console.adc.dev/type=gateway-token", sec.Labels)
		}
		if len(sec.Data) != 1 || string(sec.Data["token"]) != canary {
			t.Errorf("data keys = %v, want exactly token with the value written", keys(sec.Data))
		}
		list, err := cs.CoreV1().Secrets(ns).List(ctx, metav1.ListOptions{})
		if err != nil {
			t.Fatal(err)
		}
		for _, sec := range list.Items {
			if strings.HasPrefix(sec.Name, "adc-push-") {
				t.Errorf("a system value created Credential Secret %s", sec.Name)
			}
		}
		for i := 0; i < 2; i++ {
			if err := s.DeleteSystemValue(ctx, key); err != nil {
				t.Errorf("DeleteSystemValue #%d: %v", i+1, err)
			}
		}
		if _, err := cs.CoreV1().Secrets(ns).Get(ctx, sec.Name, metav1.GetOptions{}); !apierrors.IsNotFound(err) {
			t.Errorf("system Secret still there: %v", err)
		}
	})
}

// TestEnvtestUnavailable: IT-SW-14. With the API server stopped, every method
// returns *UnavailableError{kubernetes} within its deadline (5 s for writes,
// 3 s for Display), not a *TimeoutError.
func TestEnvtestUnavailable(t *testing.T) {
	dir, err := envtest.AssetsDir()
	if err != nil {
		t.Fatal(err)
	}
	env := &ctrlenvtest.Environment{BinaryAssetsDirectory: dir}
	cfg, err := env.Start()
	if err != nil {
		t.Fatalf("start envtest: %v", err)
	}
	stopped := false
	t.Cleanup(func() {
		if !stopped {
			_ = env.Stop()
		}
	})
	cs, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	s := New(cs, newNamespace(t, cs))
	if err := s.Put(context.Background(), ref(), value(canary)); err != nil {
		t.Fatalf("Put while the API server runs: %v", err)
	}
	if err := env.Stop(); err != nil {
		t.Fatalf("stop envtest: %v", err)
	}
	stopped = true

	ops := map[string]struct {
		deadline time.Duration
		call     func(context.Context) error
	}{
		"Put":     {5 * time.Second, func(ctx context.Context) error { return s.Put(ctx, ref(), value(canary)) }},
		"Display": {3 * time.Second, func(ctx context.Context) error { _, err := s.Display(ctx, ref()); return err }},
		"Delete":  {5 * time.Second, func(ctx context.Context) error { return s.Delete(ctx, ref()) }},
		"WriteSystemValue": {5 * time.Second, func(ctx context.Context) error {
			return s.WriteSystemValue(ctx, "adc/gateway-tokens/a", "token", []byte(canary), nil)
		}},
		"DeleteSystemValue": {5 * time.Second, func(ctx context.Context) error {
			return s.DeleteSystemValue(ctx, "adc/gateway-tokens/a")
		}},
	}
	for op, o := range ops {
		ctx, cancel := context.WithTimeout(context.Background(), o.deadline)
		start := time.Now()
		err := o.call(ctx)
		cancel()
		var ue *errs.UnavailableError
		if !errors.As(err, &ue) || ue.Dependency != errs.DependencyKubernetes {
			t.Errorf("%s: err = %v after %v, want *UnavailableError{kubernetes}", op, err, time.Since(start))
		}
		if err != nil && strings.Contains(err.Error(), canary) {
			t.Errorf("%s: canary in the error", op)
		}
	}
}

func isErr[E error](err error) bool {
	var e E
	return errors.As(err, &e)
}
