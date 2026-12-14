package inbound

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

const ns = "adc-system"

type sourceEnv struct {
	client *fake.Clientset
	src    *Source
}

func startSource(t *testing.T, wait time.Duration, objs ...*corev1.Secret) *sourceEnv {
	t.Helper()
	client := fake.NewClientset()
	for _, o := range objs {
		if _, err := client.CoreV1().Secrets(ns).Create(context.Background(), o, metav1.CreateOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	src := NewSource(SourceConfig{
		Client: client, Namespace: ns, Sides: bothSides, SecretWait: wait,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = src.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
	return &sourceEnv{client: client, src: src}
}

func secret(name, value string) *corev1.Secret {
	return &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: ns}, Data: map[string][]byte{"value": []byte(value)}}
}

func allSecrets() []*corev1.Secret {
	var out []*corev1.Secret
	for k, v := range testSecrets {
		out = append(out, secret(k.Secret, string(v)))
	}
	return out
}

func (e *sourceEnv) putTable(t *testing.T, data []byte) {
	t.Helper()
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: RouteTableConfigMap, Namespace: ns}, Data: map[string]string{RouteTableKey: string(data)}}
	ctx := context.Background()
	if _, err := e.client.CoreV1().ConfigMaps(ns).Get(ctx, cm.Name, metav1.GetOptions{}); err != nil {
		_, err = e.client.CoreV1().ConfigMaps(ns).Create(ctx, cm, metav1.CreateOptions{})
		if err != nil {
			t.Fatal(err)
		}
		return
	}
	if _, err := e.client.CoreV1().ConfigMaps(ns).Update(ctx, cm, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
}

func eventually(t *testing.T, what string, f func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !f() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func hashOfTable(t *testing.T, rt RouteTable) string {
	t.Helper()
	if err := SetHashes(&rt); err != nil {
		t.Fatal(err)
	}
	return rt.Hash
}

// Not ready until the first table is applied (docs/04 §3.17 failure modes).
func TestReadiness(t *testing.T) {
	e := startSource(t, time.Second, allSecrets()...)
	time.Sleep(100 * time.Millisecond)
	if e.src.Ready() || e.src.Table() != nil {
		t.Fatal("ready without a table")
	}
	e.putTable(t, encodeTable(t, testTable()))
	eventually(t, "ready", e.src.Ready)
	if got, want := e.src.Table().Hash, hashOfTable(t, testTable()); got != want {
		t.Errorf("hash %s, want %s", got, want)
	}
}

// IT-RT-02 keep-previous, IT-PROXY-28.
func TestBrokenTableKeepsServing(t *testing.T) {
	e := startSource(t, time.Second, allSecrets()...)
	e.putTable(t, encodeTable(t, testTable()))
	eventually(t, "first table", e.src.Ready)
	good := e.src.Table()

	e.putTable(t, []byte("version: 1\nendpoints: [\n"))
	rt := testTable()
	rt.Version = 2
	time.Sleep(100 * time.Millisecond)
	e.putTable(t, encodeTable(t, rt))
	time.Sleep(100 * time.Millisecond)
	if e.src.Table() != good {
		t.Fatal("a broken table replaced the good one")
	}

	next := testTable()
	next.Routes = next.Routes[:1]
	e.putTable(t, encodeTable(t, next))
	eventually(t, "next table", func() bool { return e.src.Table().Hash == hashOfTable(t, next) })
}

// IT-RT-04, IT-PROXY-29: a table referencing a Secret not yet cached waits
// for it (the old table serves meanwhile), and is applied after SecretWait
// if it never arrives.
func TestSecretsBeforeSwap(t *testing.T) {
	e := startSource(t, 10*time.Second, allSecrets()...)
	e.putTable(t, encodeTable(t, testTable()))
	eventually(t, "h1", e.src.Ready)
	h1 := e.src.Table().Hash

	h2 := testTable()
	h2.Endpoints = append(h2.Endpoints, EndpointEntry{Name: "ep-new", Type: TypeBearerToken, Sides: bothSides,
		Credential: &SecretKey{Secret: "adc-cred-new", Key: "value"}})
	e.putTable(t, encodeTable(t, h2))
	time.Sleep(300 * time.Millisecond)
	if e.src.Table().Hash != h1 {
		t.Fatal("h2 applied before its Secret was cached")
	}
	if _, err := e.client.CoreV1().Secrets(ns).Create(context.Background(), secret("adc-cred-new", "tok"), metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	eventually(t, "h2", func() bool { return e.src.Table().Hash == hashOfTable(t, h2) })
	if v, ok := e.src.Secret(SecretKey{Secret: "adc-cred-new", Key: "value"}); !ok || string(v) != "tok" {
		t.Errorf("new Secret = %q, %v", v, ok)
	}

	// Never arrives: applied after the bounded wait; that Endpoint has no
	// Secret (→ 503 in the handler).
	e2 := startSource(t, 200*time.Millisecond, allSecrets()...)
	e2.putTable(t, encodeTable(t, h2))
	start := time.Now()
	eventually(t, "h2 after the wait", e2.src.Ready)
	if d := time.Since(start); d < 150*time.Millisecond {
		t.Errorf("applied after %v, before the wait", d)
	}
	if _, ok := e2.src.Secret(SecretKey{Secret: "adc-cred-new", Key: "value"}); ok {
		t.Error("missing Secret reported present")
	}
}

// IT-PROXY-48: a deleted Secret is no longer served.
func TestSecretDeleted(t *testing.T) {
	e := startSource(t, time.Second, allSecrets()...)
	e.putTable(t, encodeTable(t, testTable()))
	eventually(t, "ready", e.src.Ready)
	k := SecretKey{Secret: "adc-cred-ep-bearer-token", Key: "value"}
	if _, ok := e.src.Secret(k); !ok {
		t.Fatal("Secret not cached")
	}
	if err := e.client.CoreV1().Secrets(ns).Delete(context.Background(), k.Secret, metav1.DeleteOptions{}); err != nil {
		t.Fatal(err)
	}
	eventually(t, "Secret gone", func() bool { _, ok := e.src.Secret(k); return !ok })
	if _, ok := e.src.Secret(SecretKey{Secret: "adc-cred-ep-hook-secret", Key: "value"}); !ok {
		t.Error("other Secret gone too")
	}
}

// SP-07 proxy part (T1): a changed Secret value is used without restart.
func TestSecretValueChangeWithoutRestart(t *testing.T) {
	e := startSource(t, time.Second, allSecrets()...)
	e.putTable(t, encodeTable(t, testTable()))
	eventually(t, "ready", e.src.Ready)
	k := SecretKey{Secret: "adc-cred-ep-bearer-token", Key: "value"}
	if _, err := e.client.CoreV1().Secrets(ns).Update(context.Background(), secret(k.Secret, "rotated"), metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	eventually(t, "new value", func() bool { v, _ := e.src.Secret(k); return string(v) == "rotated" })
}
