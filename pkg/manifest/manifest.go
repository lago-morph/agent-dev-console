// Package manifest holds the helpers every manifest generator shares (the
// generator core, the runtime and the other backend points): the ownership
// labels of docs/06 §1.3 and the canonical serialisation of a generated
// object into a core.Manifest (docs/04 §3.6, §4.2.8). The label values keep
// their original names (managed-by adc-runtime-adapter, adapter-version 1)
// so generated manifests stay byte-identical.
package manifest

import (
	"fmt"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/yaml"

	"github.com/lago-morph/agent-dev-console/pkg/core"
)

// Ownership labels (docs/06 §1.3).
const (
	LabelManagedBy      = "app.kubernetes.io/managed-by"
	LabelOwnerKind      = "console.adc.dev/owner-kind"
	LabelOwnerName      = "console.adc.dev/owner-name"
	LabelRuntimeAgent   = "console.adc.dev/runtime-agent"
	LabelAdapterVersion = "console.adc.dev/adapter-version"

	ManagedBy      = "adc-runtime-adapter"
	AdapterVersion = "1"
)

// Owner is the console object a generated object belongs to. RuntimeAgent
// is set only on per-agent objects.
type Owner struct {
	Kind         core.Kind
	Name         string
	RuntimeAgent string
}

// Labels returns the ownership labels of an object owned by o.
func Labels(o Owner) map[string]string {
	l := map[string]string{
		LabelManagedBy:      ManagedBy,
		LabelOwnerKind:      string(o.Kind),
		LabelOwnerName:      o.Name,
		LabelAdapterVersion: AdapterVersion,
	}
	if o.RuntimeAgent != "" {
		l[LabelRuntimeAgent] = o.RuntimeAgent
	}
	return l
}

// New returns an object with apiVersion, kind, metadata.name,
// metadata.namespace and the ownership labels of o. Callers add further
// labels with SetLabels on the result's GetLabels().
func New(apiVersion, kind, namespace, name string, o Owner) *unstructured.Unstructured {
	u := &unstructured.Unstructured{Object: map[string]any{}}
	u.SetAPIVersion(apiVersion)
	u.SetKind(kind)
	u.SetNamespace(namespace)
	u.SetName(name)
	u.SetLabels(Labels(o))
	return u
}

// Manifest serialises an object as canonical YAML (map keys sorted, so equal
// objects give byte-identical bodies).
func Manifest(u *unstructured.Unstructured) (core.Manifest, error) {
	if u.GetAPIVersion() == "" || u.GetKind() == "" || u.GetName() == "" {
		return core.Manifest{}, fmt.Errorf("manifest: object %s/%s %q lacks apiVersion, kind or name", u.GetAPIVersion(), u.GetKind(), u.GetName())
	}
	body, err := yaml.Marshal(u.Object)
	if err != nil {
		return core.Manifest{}, fmt.Errorf("manifest: %s %s/%s: %w", u.GetKind(), u.GetNamespace(), u.GetName(), err)
	}
	return core.Manifest{
		APIVersion: u.GetAPIVersion(), Kind: u.GetKind(),
		Namespace: u.GetNamespace(), Name: u.GetName(), Body: body,
	}, nil
}

// Manifests serialises objects in order with Manifest.
func Manifests(us ...*unstructured.Unstructured) ([]core.Manifest, error) {
	out := make([]core.Manifest, 0, len(us))
	for _, u := range us {
		m, err := Manifest(u)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}
