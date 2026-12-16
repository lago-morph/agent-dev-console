// Package kobj builds the External Secrets objects (ExternalSecret,
// PushSecret) of the kagent Runtime Adapter's credential generator; the
// ownership labels and canonical serialisation are in pkg/manifest.
package kobj

import (
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/lago-morph/agent-dev-console/pkg/manifest"
)

// ESO API versions (docs/06 §3.1, §3.1.1; verified on ESO 2.15, G1 SP-15,
// SP-24).
const (
	ExternalSecretAPIVersion = "external-secrets.io/v1"
	PushSecretAPIVersion     = "external-secrets.io/v1alpha1"
)

// StoreRef names an ESO SecretStore or ClusterSecretStore.
type StoreRef struct{ Kind, Name string }

func (s StoreRef) object() map[string]any {
	return map[string]any{"kind": s.Kind, "name": s.Name}
}

// ExternalSecretData is one spec.data entry of an ExternalSecret: the key of
// the materialised Secret and the remote entry and property it reads.
type ExternalSecretData struct {
	SecretKey, RemoteKey, Property string
}

// ExternalSecret returns an ESO ExternalSecret whose target Secret has the
// same name (creationPolicy Owner, docs/06 §1.4 item 4) and the data entries
// in the order given. refreshInterval is left to the ESO default (docs/06
// §3.1). annotations may be nil.
func ExternalSecret(namespace, name string, o manifest.Owner, store StoreRef, data []ExternalSecretData, annotations map[string]string) *unstructured.Unstructured {
	u := manifest.New(ExternalSecretAPIVersion, "ExternalSecret", namespace, name, o)
	if len(annotations) > 0 {
		u.SetAnnotations(annotations)
	}
	entries := make([]any, 0, len(data))
	for _, d := range data {
		entries = append(entries, map[string]any{
			"secretKey": d.SecretKey,
			"remoteRef": map[string]any{"key": d.RemoteKey, "property": d.Property},
		})
	}
	u.Object["spec"] = map[string]any{
		"secretStoreRef": store.object(),
		"target":         map[string]any{"name": name, "creationPolicy": "Owner"},
		"data":           entries,
	}
	return u
}

// PushSecret returns an ESO PushSecret named like its source Secret that
// pushes the key secretKey of that Secret to the property of the remote
// entry remoteKey: exactly one data entry, deletionPolicy Delete (the
// provider entry goes with the PushSecret) and updatePolicy Replace (docs/06
// §3.1.1, §2.4 item 1).
func PushSecret(namespace, sourceSecret string, o manifest.Owner, store StoreRef, secretKey, remoteKey, property string) *unstructured.Unstructured {
	u := manifest.New(PushSecretAPIVersion, "PushSecret", namespace, sourceSecret, o)
	u.Object["spec"] = map[string]any{
		"deletionPolicy":  "Delete",
		"updatePolicy":    "Replace",
		"secretStoreRefs": []any{store.object()},
		"selector":        map[string]any{"secret": map[string]any{"name": sourceSecret}},
		"data": []any{map[string]any{
			"match": map[string]any{
				"secretKey": secretKey,
				"remoteRef": map[string]any{"remoteKey": remoteKey, "property": property},
			},
		}},
	}
	return u
}
