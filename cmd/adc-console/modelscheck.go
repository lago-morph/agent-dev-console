package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"sigs.k8s.io/yaml"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/models"
	"github.com/lago-morph/agent-dev-console/pkg/storage"
	"github.com/lago-morph/agent-dev-console/pkg/storage/configmap"
	"github.com/lago-morph/agent-dev-console/pkg/storage/defaults"
)

// errBlocked is returned when objects block the upgrade (exit code 1).
var errBlocked = errors.New("models-check: the new values remove what console objects use; the upgrade is blocked")

// modelsCheck is the subcommand `adc-console models-check` that the chart's
// pre-upgrade hook Job adc-models-check runs (docs/04 §3.16, §9.5 step 5;
// docs/00 §19.3 A-42, §19.6 Q-51; docs/08 I-38). It reads the Models and
// Endpoints from the console-object ConfigMaps of the namespace and reports,
// one line per blocking object, what the next values remove that they use:
// a provider, model id, field or enum value (ModelCatalog.Removed), or the
// inbound.<side>.baseUrl of a side an Endpoint is exposed on. It returns
// errBlocked if anything blocks. kube nil is the in-cluster client.
func modelsCheck(ctx context.Context, out io.Writer, args []string, kube kubernetes.Interface) error {
	fs := flag.NewFlagSet("models-check", flag.ContinueOnError)
	var (
		currentPath = fs.String("current", "", "configuration file of the installed release (ConfigMap adc-config)")
		nextPath    = fs.String("next", "", "configuration file of the upgrade")
		namespace   = fs.String("namespace", "", "console namespace (the console-object ConfigMaps)")
	)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *currentPath == "" || *nextPath == "" || *namespace == "" {
		return errors.New("models-check: --current, --next and --namespace are required")
	}
	current, err := readCheckConfig(*currentPath)
	if err != nil {
		return err
	}
	next, err := readCheckConfig(*nextPath)
	if err != nil {
		return err
	}
	curCatalog, err := models.NewModelCatalog(current.Models)
	if err != nil {
		return fmt.Errorf("models-check: current values: %w", err)
	}
	nextCatalog, err := models.NewModelCatalog(next.Models)
	if err != nil {
		return fmt.Errorf("models-check: new values: %w", err)
	}
	kd, err := defaults.Parse(current.Defaults)
	if err != nil {
		return fmt.Errorf("models-check: current values: %w", err)
	}
	backend, err := configmap.New(configmap.Options{Namespace: *namespace, Flags: defaults.Flags(kd)})
	if err != nil {
		return err
	}
	if kube == nil {
		if kube, err = inClusterClient(); err != nil {
			return err
		}
	}
	ms, eps, err := listModelsAndEndpoints(ctx, kube, *namespace, backend.Codec())
	if err != nil {
		return err
	}

	violations := curCatalog.Removed(nextCatalog, ms)
	for _, ep := range eps {
		for _, s := range []struct {
			on   bool
			side string
			url  string
		}{
			{ep.Spec.Internal, "internal", next.Inbound.Internal.BaseURL},
			{ep.Spec.External, "external", next.Inbound.External.BaseURL},
		} {
			if s.on && s.url == "" {
				violations = append(violations, models.Violation{Kind: "Endpoint", Object: ep.Name, What: "inbound." + s.side + ".baseUrl"})
			}
		}
	}
	for _, v := range violations {
		_, _ = fmt.Fprintf(out, "%s %s uses %s, which the new values remove\n", v.Kind, v.Object, v.What)
	}
	if len(violations) > 0 {
		return errBlocked
	}
	_, _ = fmt.Fprintf(out, "models-check: %d Models and %d Endpoints are compatible with the new values\n", len(ms), len(eps))
	return nil
}

// readCheckConfig reads the parts of a configuration file models-check
// needs (models, inbound, defaults). Unlike LoadConfig it requires no other
// key: the check needs only these.
func readCheckConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("models-check: %w", err)
	}
	var c Config
	if err := yaml.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("models-check: %s: %w", path, err)
	}
	return &c, nil
}

// listModelsAndEndpoints decodes the Model and Endpoint ConfigMaps of the
// namespace, in name order. A ConfigMap that does not decode fails the check:
// it cannot be verified.
func listModelsAndEndpoints(ctx context.Context, kube kubernetes.Interface, ns string, codec storage.ObjectCodec) ([]v1alpha1.Model, []v1alpha1.Endpoint, error) {
	list, err := kube.CoreV1().ConfigMaps(ns).List(ctx, metav1.ListOptions{LabelSelector: configmap.LabelManaged + "=true"})
	if err != nil {
		return nil, nil, fmt.Errorf("models-check: list ConfigMaps in %s: %w", ns, err)
	}
	items := list.Items
	sort.Slice(items, func(i, j int) bool { return items[i].Name < items[j].Name })
	var (
		ms  []v1alpha1.Model
		eps []v1alpha1.Endpoint
	)
	for i := range items {
		kind := items[i].Labels[configmap.LabelKind]
		if kind != storage.KindLower(core.KindModel) && kind != storage.KindLower(core.KindEndpoint) {
			continue
		}
		obj, err := decodeConfigMap(codec, &items[i])
		if err != nil {
			return nil, nil, fmt.Errorf("models-check: ConfigMap %s: %w", items[i].Name, err)
		}
		meta := metav1.ObjectMeta{Name: obj.GetName()}
		switch spec := obj.(*storage.Record).Spec.(type) {
		case *v1alpha1.ModelSpec:
			ms = append(ms, v1alpha1.Model{ObjectMeta: meta, Spec: *spec})
		case *v1alpha1.EndpointSpec:
			eps = append(eps, v1alpha1.Endpoint{ObjectMeta: meta, Spec: *spec})
		}
	}
	return ms, eps, nil
}

// decodeConfigMap decodes a live ConfigMap with the codec. Only the envelope
// is passed on: the cluster adds metadata (uid, resourceVersion, Argo CD
// tracking annotations, ...) that is not part of the stored manifest.
func decodeConfigMap(codec storage.ObjectCodec, cm *corev1.ConfigMap) (storage.Object, error) {
	pick := func(m map[string]string, keys ...string) map[string]string {
		out := map[string]string{}
		for _, k := range keys {
			if v, ok := m[k]; ok {
				out[k] = v
			}
		}
		return out
	}
	manifest := map[string]any{
		"apiVersion": "v1",
		"kind":       "ConfigMap",
		"metadata": map[string]any{
			"name":        cm.Name,
			"namespace":   cm.Namespace,
			"labels":      pick(cm.Labels, configmap.LabelManaged, configmap.LabelKind, configmap.LabelID, configmap.LabelName),
			"annotations": pick(cm.Annotations, configmap.AnnotationKind, configmap.AnnotationVersion),
		},
		"data": cm.Data,
	}
	b, err := yaml.Marshal(manifest)
	if err != nil {
		return nil, err
	}
	return codec.Decode(b)
}
