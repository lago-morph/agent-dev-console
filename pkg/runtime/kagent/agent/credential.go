package agent

import (
	"fmt"
	"strconv"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/manifest"
	"github.com/lago-morph/agent-dev-console/pkg/runtime/kagent/kobj"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// Names and keys of the Credential objects (docs/06 §1.2, §3.1, §3.1.1).
const (
	// CredentialValueKey is the key of the value in the value Secret, in the
	// materialised Secret and the property of the remote entry.
	CredentialValueKey = "value"
	// ForceSyncAnnotation carries the Credential's valueVersion, so that ESO
	// re-reads a changed value (docs/06 §3.1) and, on the PushSecret, pushes
	// it again (09 A-59 option a, provisional default adc-w0t.md C-4).
	ForceSyncAnnotation = "force-sync"
	// SyncWaveAnnotation orders the ArgoCD sync of the generated manifests.
	SyncWaveAnnotation = "argocd.argoproj.io/sync-wave"
	// PushSecretSyncWave is earlier than ExternalSecretSyncWave, so that a
	// changed value reaches the store before the consumers re-read it (09
	// A-60, provisional default adc-w0t.md C-4).
	PushSecretSyncWave     = "-1"
	ExternalSecretSyncWave = "0"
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
// Both kinds carry force-sync "<valueVersion>", so the value-write commit
// (which bumps valueVersion) changes every manifest: the PushSecret pushes the
// new value, the ExternalSecrets re-read it. The PushSecret is in an earlier
// ArgoCD sync wave than the ExternalSecrets (09 A-59, A-60; provisional
// default adc-w0t.md C-4). Another answer (a short refreshInterval) changes
// only this function.
//
// For a Kubernetes-backed store the ExternalSecret reads the value Secret
// itself (remote key adc-push-<id>, G1 SP-15, docs/06 I-06-8). Errors: a
// Credential without the stable id label.
func (g *Generator) Credential(c *v1alpha1.Credential, consumerNamespaces []string) ([]core.Manifest, error) {
	id := c.Labels[v1alpha1.LabelID]
	if id == "" {
		return nil, fmt.Errorf("agent: Credential %q has no label %s", c.Name, v1alpha1.LabelID)
	}
	owner := manifest.Owner{Kind: core.KindCredential, Name: c.Name}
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
	forceSync := strconv.FormatInt(version, 10)
	var objs []*unstructured.Unstructured
	for _, ns := range consumerNamespaces {
		objs = append(objs, kobj.ExternalSecret(ns, CredentialSecretName(c.Name), owner, store,
			[]kobj.ExternalSecretData{{SecretKey: CredentialValueKey, RemoteKey: remoteKey, Property: CredentialValueKey}},
			map[string]string{ForceSyncAnnotation: forceSync, SyncWaveAnnotation: ExternalSecretSyncWave}))
	}
	if !inKubernetes {
		ps := kobj.PushSecret(g.cfg.ConsoleNamespace, ValueSecretName(id), owner, store,
			CredentialValueKey, src.Key, CredentialValueKey)
		ps.SetAnnotations(map[string]string{ForceSyncAnnotation: forceSync, SyncWaveAnnotation: PushSecretSyncWave})
		objs = append(objs, ps)
	}
	return manifest.Manifests(objs...)
}
