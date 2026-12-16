package manifesttest

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	utilyaml "k8s.io/apimachinery/pkg/util/yaml"
	"k8s.io/client-go/discovery"
	"k8s.io/client-go/discovery/cached/memory"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/restmapper"
	"sigs.k8s.io/yaml"
)

// FieldManager is the field manager of the dry-run applies.
const FieldManager = "adc-golden-dry-run"

// DryRunner applies manifests to an API server with server-side apply in
// dry-run mode and strict field validation (docs/10 §3, Golden / envtest
// stage): the server checks each object against its CRD schema (unknown
// fields, types, enums, CEL rules) and stores nothing. The namespaces the
// objects name are created for real, since a dry-run apply into a missing
// namespace fails.
type DryRunner struct {
	dyn        dynamic.Interface
	core       kubernetes.Interface
	mapper     meta.RESTMapper
	namespaces map[string]bool
}

// NewDryRunner returns a DryRunner for the API server of cfg.
func NewDryRunner(cfg *rest.Config) (*DryRunner, error) {
	dyn, err := dynamic.NewForConfig(cfg)
	if err != nil {
		return nil, err
	}
	core, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		return nil, err
	}
	dc, err := discovery.NewDiscoveryClientForConfig(cfg)
	if err != nil {
		return nil, err
	}
	return &DryRunner{
		dyn:        dyn,
		core:       core,
		mapper:     restmapper.NewDeferredDiscoveryRESTMapper(memory.NewMemCacheClient(dc)),
		namespaces: map[string]bool{},
	}, nil
}

// Documents splits a multi-document YAML stream (as Join writes it) into its
// non-empty documents.
func Documents(stream []byte) ([][]byte, error) {
	r := utilyaml.NewYAMLReader(bufio.NewReader(bytes.NewReader(stream)))
	var docs [][]byte
	for {
		doc, err := r.Read()
		if errors.Is(err, io.EOF) {
			return docs, nil
		}
		if err != nil {
			return nil, err
		}
		if len(bytes.TrimSpace(doc)) == 0 {
			continue
		}
		docs = append(docs, doc)
	}
}

// Apply dry-runs one manifest (YAML or JSON). The error is the API server's
// answer when it rejects the object.
func (d *DryRunner) Apply(ctx context.Context, manifest []byte) error {
	obj := &unstructured.Unstructured{}
	j, err := yaml.YAMLToJSON(manifest)
	if err != nil {
		return fmt.Errorf("parse manifest: %w", err)
	}
	if err := obj.UnmarshalJSON(j); err != nil {
		return fmt.Errorf("parse manifest: %w", err)
	}
	gvk := obj.GroupVersionKind()
	m, err := d.mapper.RESTMapping(gvk.GroupKind(), gvk.Version)
	if err != nil {
		return fmt.Errorf("%s: %w", gvk, err)
	}
	var ri dynamic.ResourceInterface = d.dyn.Resource(m.Resource)
	if m.Scope.Name() == meta.RESTScopeNameNamespace {
		ns := obj.GetNamespace()
		if ns == "" {
			return fmt.Errorf("%s %s: namespaced object without metadata.namespace", gvk.Kind, obj.GetName())
		}
		if err := d.ensureNamespace(ctx, ns); err != nil {
			return err
		}
		ri = d.dyn.Resource(m.Resource).Namespace(ns)
	}
	force := true
	_, err = ri.Patch(ctx, obj.GetName(), types.ApplyPatchType, j, metav1.PatchOptions{
		DryRun:          []string{metav1.DryRunAll},
		FieldManager:    FieldManager,
		Force:           &force,
		FieldValidation: "Strict",
	})
	return err
}

func (d *DryRunner) ensureNamespace(ctx context.Context, ns string) error {
	if d.namespaces[ns] {
		return nil
	}
	_, err := d.core.CoreV1().Namespaces().Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: ns}}, metav1.CreateOptions{})
	if err != nil && !apierrors.IsAlreadyExists(err) {
		return fmt.Errorf("create namespace %s: %w", ns, err)
	}
	d.namespaces[ns] = true
	return nil
}
