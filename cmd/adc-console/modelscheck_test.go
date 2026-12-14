package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

const checkNS = "adc-system"

// objectConfigMap is a console-object ConfigMap as Argo CD applies it
// (docs/05 §2.0), with metadata the cluster and Argo CD add.
func objectConfigMap(kind, lowerKind, id, name, spec string) *corev1.ConfigMap {
	return &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name: lowerKind + "." + id, Namespace: checkNS, ResourceVersion: "7",
			Labels: map[string]string{
				"console.adc.dev/managed": "true", "console.adc.dev/kind": lowerKind,
				"console.adc.dev/id": id, "console.adc.dev/name": name,
				"app.kubernetes.io/instance": "adc-objects",
			},
			Annotations: map[string]string{
				"console.adc.dev/kind": kind, "console.adc.dev/schema-version": "v1alpha1",
				"argocd.argoproj.io/tracking-id": "adc-objects:/ConfigMap:" + checkNS + "/" + lowerKind + "." + id,
			},
		},
		Data: map[string]string{"spec.yaml": spec},
	}
}

// checkObjects are the fixture objects: Model alpha uses claude-haiku-5-5,
// the field maxTokens and the enum value 1h of cacheTTL; Model beta uses
// claude-sonnet-5-5 and no field; Endpoint api is internal only. A Worker
// is ignored by the check.
func checkObjects() []*corev1.ConfigMap {
	return []*corev1.ConfigMap{
		objectConfigMap("Model", "model", "0b0c1d2e-0000-4000-8000-000000000002", "alpha", `
provider: anthropic
modelId: claude-haiku-5-5
baseUrl: https://api.anthropic.com
secretRef: {name: anthropic, key: api_key}
fields:
  maxTokens: 8192
  cacheTTL: 1h
`),
		objectConfigMap("Model", "model", "0b0c1d2e-0000-4000-8000-000000000003", "beta", `
provider: anthropic
modelId: claude-sonnet-5-5
baseUrl: https://api.anthropic.com
secretRef: {name: anthropic, key: api_key}
`),
		objectConfigMap("Endpoint", "endpoint", "0b0c1d2e-0000-4000-8000-000000000009", "api", `
type: bearer-token
secretRef: {name: api-token, key: token}
internal: true
`),
		objectConfigMap("Worker", "worker", "0b0c1d2e-0000-4000-8000-000000000001", "w", "not: [a, valid, worker"),
	}
}

// runCheck runs models-check with the chart-rendered configuration as the
// current values and edit applied to it as the new values.
func runCheck(t *testing.T, edit func(string) string, objs ...*corev1.ConfigMap) (string, error) {
	t.Helper()
	current, err := os.ReadFile("testdata/adc-config.yaml")
	if err != nil {
		t.Fatal(err)
	}
	next := edit(string(current))
	dir := t.TempDir()
	cur, nxt := filepath.Join(dir, "current.yaml"), filepath.Join(dir, "next.yaml")
	if err := os.WriteFile(cur, current, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(nxt, []byte(next), 0o600); err != nil {
		t.Fatal(err)
	}
	kube := fake.NewClientset()
	for _, o := range objs {
		if _, err := kube.CoreV1().ConfigMaps(checkNS).Create(context.Background(), o, metav1.CreateOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	err = modelsCheck(context.Background(), &out, []string{"--current=" + cur, "--next=" + nxt, "--namespace=" + checkNS}, kube)
	return out.String(), err
}

// replace is an edit of the values text; old must occur in it.
func replace(old, new string) func(string) string {
	return func(s string) string {
		if !strings.Contains(s, old) {
			panic("fixture text not found: " + old)
		}
		return strings.Replace(s, old, new, 1)
	}
}

func TestModelsCheck(t *testing.T) {
	for _, tc := range []struct {
		name  string
		edit  func(string) string
		block string // "" = passes
	}{
		{"unchanged", func(s string) string { return s }, ""},
		{"used model removed", replace("      - claude-sonnet-5-5\n", ""),
			"Model beta uses model id anthropic/claude-sonnet-5-5, which the new values remove"},
		{"used field removed", replace("      - name: maxTokens\n        type: integer\n", ""),
			"Model alpha uses field anthropic.maxTokens, which the new values remove"},
		{"used enum value removed", replace("        - 5m\n        - 1h\n", "        - 5m\n"),
			`Model alpha uses value "1h" of field anthropic.cacheTTL, which the new values remove`},
		{"used base URL emptied", replace("baseUrl: https://adc-api.mvp.int.shareplay.com", `baseUrl: ""`),
			"Endpoint api uses inbound.internal.baseUrl, which the new values remove"},
		{"unused model removed", replace("      - claude-opus-5-5\n", ""), ""},
		{"unused field removed", replace("      - default: false\n        name: promptCaching\n        type: boolean\n", ""), ""},
		{"unused base URL emptied", replace("baseUrl: https://adc-api.shareplay.com", `baseUrl: ""`), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, err := runCheck(t, tc.edit, checkObjects()...)
			if tc.block == "" {
				if err != nil {
					t.Fatalf("blocked: %v\n%s", err, out)
				}
				if !strings.Contains(out, "2 Models and 1 Endpoints are compatible") {
					t.Errorf("output %q", out)
				}
				return
			}
			if !errors.Is(err, errBlocked) {
				t.Fatalf("err = %v, want errBlocked; output:\n%s", err, out)
			}
			if strings.TrimSpace(out) != tc.block {
				t.Errorf("output:\n%s\nwant:\n%s", out, tc.block)
			}
		})
	}
}

func TestModelsCheckFailsOnUndecodableModel(t *testing.T) {
	bad := objectConfigMap("Model", "model", "0b0c1d2e-0000-4000-8000-00000000000b", "bad", "provider: anthropic\nunknownKey: 1\n")
	_, err := runCheck(t, replace("      - claude-opus-5-5\n", ""), append(checkObjects(), bad)...)
	if err == nil || errors.Is(err, errBlocked) || !strings.Contains(err.Error(), "model.0b0c1d2e-0000-4000-8000-00000000000b") {
		t.Fatalf("err = %v, want a decode error naming the ConfigMap", err)
	}
}

func TestModelsCheckRequiresFlags(t *testing.T) {
	err := modelsCheck(context.Background(), &bytes.Buffer{}, []string{"--current=a"}, fake.NewClientset())
	if err == nil || !strings.Contains(err.Error(), "--next") {
		t.Fatalf("err = %v", err)
	}
}
