package contracttest

import (
	"reflect"
	"sort"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/yaml"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/secretstore"
)

// SecretStore is the contract suite of secretstore.Generator (docs/04 §4.4),
// for the ESO implementation and for fakes.SecretStore alike: deterministic
// generation, well-formed manifests, and the names of the objects the
// interface itself names. The field-level output of the ESO implementation
// (docs/06 §3.1, §3.1.1) is its golden suite, not this one.
//
// GenerateCredential also returns the PushSecret adc-push-<id> when the store
// is outside Kubernetes (provisional R0 decision, bead adc-mee); the suite
// does not know the store, so it accepts a PushSecret but does not require
// one, and requires that it carries the stable id.
//
// newGenerator returns a generator for one test.
func SecretStore(t *testing.T, newGenerator func(t *testing.T) secretstore.Generator) {
	const credID = "11111111-1111-4111-8111-111111111111"
	credential := &v1alpha1.Credential{
		ObjectMeta: metav1.ObjectMeta{Name: "api-bearer-token", Labels: map[string]string{v1alpha1.LabelID: credID}},
		Spec: v1alpha1.CredentialSpec{
			Type: v1alpha1.CredentialTypeBearerToken,
			Source: v1alpha1.CredentialSource{RemoteRef: v1alpha1.CredentialRemoteRef{
				StoreRef: v1alpha1.SecretStoreRef{Kind: "ClusterSecretStore", Name: "adc-store"},
				Key:      "adc/credentials/11111111-1111-4111-8111-111111111111",
			}},
			ValueVersion: 1,
		},
	}
	generate := func(t *testing.T, g secretstore.Generator, namespaces []string) []core.Manifest {
		t.Helper()
		out, err := g.GenerateCredential(credential, namespaces)
		if err != nil {
			t.Fatalf("GenerateCredential: %v", err)
		}
		return out
	}
	consumers := []string{"ns-one", "ns-two"}

	t.Run("GenerationIsDeterministic", func(t *testing.T) {
		// The same input produces byte-identical manifests, from the same
		// generator and from a second one.
		g := newGenerator(t)
		first, second := generate(t, g, consumers), generate(t, g, consumers)
		other := generate(t, newGenerator(t), consumers)
		if !reflect.DeepEqual(first, second) {
			t.Error("two calls on one generator differ")
		}
		if !reflect.DeepEqual(first, other) {
			t.Error("two generators differ")
		}
	})

	t.Run("ManifestsAreWellFormed", func(t *testing.T) {
		// A Manifest is one object: Body is its YAML and agrees with the
		// APIVersion, Kind, Namespace and Name fields; no two manifests of
		// one call are the same object.
		out := generate(t, newGenerator(t), consumers)
		if len(out) == 0 {
			t.Error("GenerateCredential returned no manifest")
		}
		seen := map[string]bool{}
		for _, m := range out {
			id := m.APIVersion + "/" + m.Kind + "/" + m.Namespace + "/" + m.Name
			if m.APIVersion == "" || m.Kind == "" || m.Name == "" {
				t.Errorf("manifest %q lacks apiVersion, kind or name", id)
			}
			if seen[id] {
				t.Errorf("object %q is generated twice", id)
			}
			seen[id] = true
			var body struct {
				APIVersion string `json:"apiVersion"`
				Kind       string `json:"kind"`
				Metadata   struct {
					Name      string `json:"name"`
					Namespace string `json:"namespace"`
				} `json:"metadata"`
			}
			if err := yaml.Unmarshal(m.Body, &body); err != nil {
				t.Errorf("Body of %q is not YAML: %v", id, err)
				continue
			}
			if body.APIVersion != m.APIVersion || body.Kind != m.Kind ||
				body.Metadata.Name != m.Name || body.Metadata.Namespace != m.Namespace {
				t.Errorf("Body of %q says %s/%s/%s/%s", id,
					body.APIVersion, body.Kind, body.Metadata.Namespace, body.Metadata.Name)
			}
		}
	})

	t.Run("GenerateCredential", func(t *testing.T) {
		// One ExternalSecret adc-cred-<name> per consuming namespace, none
		// without consumers; a PushSecret, if any, is adc-push-<id> (see the
		// suite's comment).
		none := generate(t, newGenerator(t), nil)
		for _, m := range none {
			if m.Kind == "ExternalSecret" {
				t.Errorf("without consumers: got ExternalSecret %s/%s", m.Namespace, m.Name)
			}
		}
		out := generate(t, newGenerator(t), consumers)
		var namespaces []string
		for _, m := range append(out, none...) {
			if m.Kind == "PushSecret" && m.Name != "adc-push-"+credID {
				t.Errorf("got PushSecret %s/%s, want the name adc-push-%s", m.Namespace, m.Name, credID)
			}
		}
		for _, m := range out {
			if m.Kind != "ExternalSecret" {
				continue
			}
			if m.Name != "adc-cred-api-bearer-token" {
				t.Errorf("got ExternalSecret %s/%s, want the name adc-cred-api-bearer-token", m.Namespace, m.Name)
			}
			namespaces = append(namespaces, m.Namespace)
		}
		sort.Strings(namespaces)
		if !equalStrings(namespaces, consumers) {
			t.Errorf("ExternalSecret namespaces = %v, want one in each of %v", namespaces, consumers)
		}
	})
}
