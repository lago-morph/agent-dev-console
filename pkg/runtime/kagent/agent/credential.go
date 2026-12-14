package agent

import (
	"fmt"
	"strconv"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/runtime/kagent/kobj"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// Names and keys of the Credential objects (docs/06 §1.2, §3.1, §3.1.1).
const (
	// CredentialValueKey is the key of the value in the value Secret, in the
	// materialised Secret and the property of the remote entry.
	CredentialValueKey = "value"
	// ForceSyncAnnotation carries the Credential's valueVersion, so that ESO
	// re-reads a changed value (docs/06 §3.1).
	ForceSyncAnnotation = "force-sync"
)

// CredentialSecretName is the ExternalSecret (and Secret) adc-cred-<cred>.
func CredentialSecretName(credential string) string { return "adc-cred-" + credential }

// ValueSecretName is the value Secret adc-push-<cred-id> that the
// CredentialStore writes, and the name of its PushSecret.
func ValueSecretName(id string) string { return "adc-push-" + id }

// Credential returns, for a Credential, one ExternalSecret adc-cred-<cred>
// per consumer namespace in the order given and, when its store is outside
// Kubernetes, the PushSecret adc-push-<id> in the console namespace
// (runtime.RuntimeAdapter.GenerateCredential; docs/06 §3.1, §3.1.1).
//
// For a Kubernetes-backed store the ExternalSecret reads the value Secret
// itself (remote key adc-push-<id>, G1 SP-15, docs/06 I-06-8). Errors: a
// Credential without the stable id label.
func (g *Generator) Credential(c *v1alpha1.Credential, consumerNamespaces []string) ([]core.Manifest, error) {
	id := c.Labels[v1alpha1.LabelID]
	if id == "" {
		return nil, fmt.Errorf("agent: Credential %q has no label %s", c.Name, v1alpha1.LabelID)
	}
	owner := kobj.Owner{Kind: core.KindCredential, Name: c.Name}
	src := c.Spec.Source.RemoteRef
	store := kobj.StoreRef{Kind: src.StoreRef.Kind, Name: src.StoreRef.Name}
	inKubernetes := g.cfg.KubernetesStore != nil &&
		g.cfg.KubernetesStore.Kind == store.Kind && g.cfg.KubernetesStore.Name == store.Name
	remoteKey := src.Key
	if inKubernetes {
		remoteKey = ValueSecretName(id)
	}
	version := c.Spec.ValueVersion
	if version == 0 {
		version = 1 // the CRD default (docs/05 §3.1)
	}
	var objs []*unstructured.Unstructured
	for _, ns := range consumerNamespaces {
		objs = append(objs, kobj.ExternalSecret(ns, CredentialSecretName(c.Name), owner, store,
			[]kobj.ExternalSecretData{{SecretKey: CredentialValueKey, RemoteKey: remoteKey, Property: CredentialValueKey}},
			map[string]string{ForceSyncAnnotation: strconv.FormatInt(version, 10)}))
	}
	if !inKubernetes {
		objs = append(objs, kobj.PushSecret(g.cfg.ConsoleNamespace, ValueSecretName(id), owner, store,
			CredentialValueKey, src.Key, CredentialValueKey))
	}
	return kobj.Manifests(objs...)
}
