package agent

import (
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/runtime/kagent/kagenttest"
)

const (
	testConsoleNS = "adc-system"
	testRuntimeNS = "adc-runtime"
)

func testConfig() Config {
	return Config{ConsoleNamespace: testConsoleNS, RuntimeNamespace: testRuntimeNS}
}

func testCredential(store string) *v1alpha1.Credential {
	const id = "0b6f2c1e-8d1a-4b7e-9f3a-5c2d7e8f9a01"
	return &v1alpha1.Credential{
		ObjectMeta: metav1.ObjectMeta{Name: "anthropic-api-key", Labels: map[string]string{v1alpha1.LabelID: id}},
		Spec: v1alpha1.CredentialSpec{
			Type: v1alpha1.CredentialTypeAPIKey,
			Source: v1alpha1.CredentialSource{RemoteRef: v1alpha1.CredentialRemoteRef{
				StoreRef: v1alpha1.SecretStoreRef{Kind: "ClusterSecretStore", Name: store},
				Key:      "adc/credentials/" + id,
			}},
			ValueVersion: 3,
		},
	}
}

func TestGenerateCredential(t *testing.T) {
	k8sStore := Config{ConsoleNamespace: testConsoleNS, RuntimeNamespace: testRuntimeNS,
		KubernetesStore: &StoreRef{Kind: "ClusterSecretStore", Name: "adc-k8s"}}
	for _, c := range []struct {
		golden     string
		cfg        Config
		store      string
		namespaces []string
	}{
		// IT-RA-02: one ExternalSecret per consumer namespace; a store
		// outside Kubernetes also gets the PushSecret.
		{"credential-two-namespaces", testConfig(), "adc-store", []string{testRuntimeNS, testConsoleNS}},
		// No consumers: only the PushSecret.
		{"credential-no-consumers", testConfig(), "adc-store", nil},
		// Kubernetes-backed store: no PushSecret; the ExternalSecret reads
		// the value Secret adc-push-<id> (G1 SP-15).
		{"credential-kubernetes-store", k8sStore, "adc-k8s", []string{testRuntimeNS}},
		// A store other than the configured Kubernetes-backed one is outside
		// Kubernetes.
		{"credential-other-store", k8sStore, "adc-store", []string{testConsoleNS}},
	} {
		t.Run(c.golden, func(t *testing.T) {
			out, err := New(c.cfg).Credential(testCredential(c.store), c.namespaces)
			if err != nil {
				t.Fatal(err)
			}
			kagenttest.Golden(t, c.golden, out)
		})
	}
}

// A valueVersion bump (the value-write commit) changes the PushSecret, so
// ArgoCD applies it and ESO pushes the new value (09 A-59, adc-w0t.md C-4).
func TestGenerateCredentialValueVersionBumpChangesPushSecret(t *testing.T) {
	g := New(testConfig())
	pushSecret := func(version int64) string {
		t.Helper()
		cr := testCredential("adc-store")
		cr.Spec.ValueVersion = version
		out, err := g.Credential(cr, nil)
		if err != nil {
			t.Fatal(err)
		}
		if len(out) != 1 || out[0].Kind != "PushSecret" {
			t.Fatalf("want only the PushSecret, got %d manifests", len(out))
		}
		return string(out[0].Body)
	}
	before, after := pushSecret(3), pushSecret(4)
	if before == after {
		t.Fatal("valueVersion 3 -> 4 left the PushSecret unchanged")
	}
	if !strings.Contains(after, `force-sync: "4"`) {
		t.Errorf("PushSecret after the bump has no force-sync \"4\":\n%s", after)
	}
}

func TestGenerateCredentialNeedsID(t *testing.T) {
	cr := testCredential("adc-store")
	cr.Labels = nil
	if _, err := New(testConfig()).Credential(cr, nil); err == nil {
		t.Error("Credential without id: no error")
	}
}
