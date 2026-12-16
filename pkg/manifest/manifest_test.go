package manifest

import (
	"testing"

	"github.com/lago-morph/agent-dev-console/pkg/core"
)

func TestLabels(t *testing.T) {
	l := Labels(Owner{Kind: core.KindWorker, Name: "review", RuntimeAgent: "review-alpha"})
	want := map[string]string{
		"app.kubernetes.io/managed-by":    "adc-runtime-adapter",
		"console.adc.dev/owner-kind":      "Worker",
		"console.adc.dev/owner-name":      "review",
		"console.adc.dev/runtime-agent":   "review-alpha",
		"console.adc.dev/adapter-version": "1",
	}
	if len(l) != len(want) {
		t.Fatalf("Labels = %v, want %v", l, want)
	}
	for k, v := range want {
		if l[k] != v {
			t.Errorf("label %s = %q, want %q", k, l[k], v)
		}
	}
	if _, ok := Labels(Owner{Kind: core.KindModel, Name: "alpha"})[LabelRuntimeAgent]; ok {
		t.Error("runtime-agent label set on an object that is not per agent")
	}
}

func TestManifestIsCanonical(t *testing.T) {
	u := New("v1", "ConfigMap", "adc-runtime", "adc-prompt-base", Owner{Kind: core.KindPrompt, Name: "base"})
	u.Object["data"] = map[string]any{"prompt": "Be brief.", "a": "first"}
	m, err := Manifest(u)
	if err != nil {
		t.Fatal(err)
	}
	if m.APIVersion != "v1" || m.Kind != "ConfigMap" || m.Namespace != "adc-runtime" || m.Name != "adc-prompt-base" {
		t.Errorf("manifest identity = %+v", m)
	}
	want := `apiVersion: v1
data:
  a: first
  prompt: Be brief.
kind: ConfigMap
metadata:
  labels:
    app.kubernetes.io/managed-by: adc-runtime-adapter
    console.adc.dev/adapter-version: "1"
    console.adc.dev/owner-kind: Prompt
    console.adc.dev/owner-name: base
  name: adc-prompt-base
  namespace: adc-runtime
`
	if string(m.Body) != want {
		t.Errorf("body:\n%s\nwant:\n%s", m.Body, want)
	}
}

func TestManifestNeedsIdentity(t *testing.T) {
	u := New("v1", "ConfigMap", "ns", "", Owner{Kind: core.KindPrompt, Name: "p"})
	if _, err := Manifest(u); err == nil {
		t.Error("Manifest of an object without a name: no error")
	}
}
