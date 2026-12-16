package agent

import (
	"errors"
	"testing"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
	"github.com/lago-morph/agent-dev-console/pkg/manifest/manifesttest"
	"github.com/lago-morph/agent-dev-console/pkg/runtime"
)

func testConfig() Config {
	return Config{ConsoleNamespace: "adc-system", RuntimeNamespace: "adc-runtime"}
}

// commonFields are the shipped Helm models.commonFields (docs/05 §3.2.1).
var commonFields = []string{"stream", "defaultHeaders", "tls.disableVerify"}

func modelConfig() Config {
	c := testConfig()
	c.CommonFields = commonFields
	return c
}

func fields(kv map[string]string) map[string]apiextensionsv1.JSON {
	if kv == nil {
		return nil
	}
	out := map[string]apiextensionsv1.JSON{}
	for k, v := range kv {
		out[k] = apiextensionsv1.JSON{Raw: []byte(v)}
	}
	return out
}

func anthropicModel(f map[string]string) *v1alpha1.Model {
	return &v1alpha1.Model{
		ObjectMeta: metav1.ObjectMeta{Name: "alpha"},
		Spec: v1alpha1.ModelSpec{
			Provider: v1alpha1.ModelProviderAnthropic,
			ModelID:  "claude-haiku-5-5",
			BaseURL:  "https://stub-llm.test/anthropic",
			Fields:   fields(f),
		},
	}
}

func TestGenerateModel(t *testing.T) {
	fromCredential := runtime.SecretKeyRef{Name: "adc-cred-stub-inference", Key: "value", FromCredential: "stub-inference"}
	for _, c := range []struct {
		golden string
		model  *v1alpha1.Model
		cred   runtime.SecretKeyRef
	}{
		// IT-RAG-01 / IT-RA-05: G-MODEL-ANTHROPIC.
		{"model-anthropic", anthropicModel(map[string]string{"maxTokens": "1024"}), fromCredential},
		// IT-RAG-02: no fields -> the block holds only baseUrl; then only
		// temperature (a decimal, stored and sent as a string).
		{"model-no-fields", anthropicModel(nil), fromCredential},
		{"model-only-temperature", anthropicModel(map[string]string{"temperature": `"0.2"`}), fromCredential},
		// IT-RAG-53: secretRef as given.
		{"model-secretref", anthropicModel(map[string]string{"maxTokens": "1024"}),
			runtime.SecretKeyRef{Name: "platform-anthropic", Key: "api_key"}},
		// IT-RAG-54: one field of every type of the Anthropic and common
		// fields; nested common field tls.disableVerify; empty values are
		// not written.
		{"model-every-type", anthropicModel(map[string]string{
			"maxTokens":         "16000",
			"temperature":       `"0.7"`,
			"topP":              `"0.95"`,
			"topK":              "40",
			"promptCaching":     "true",
			"cacheTTL":          `"1h"`,
			"stream":            "false",
			"defaultHeaders":    `{"X-Team":"review","X-Trace":"on"}`,
			"tls.disableVerify": "true",
			"unsetString":       `""`,
			"unsetNull":         "null",
		}), fromCredential},
	} {
		t.Run(c.golden, func(t *testing.T) {
			out, err := New(modelConfig()).Model(c.model, c.cred)
			if err != nil {
				t.Fatal(err)
			}
			manifesttest.Golden(t, c.golden, out)
		})
	}
}

func TestGenerateModelUnsupportedProvider(t *testing.T) {
	for _, p := range []v1alpha1.ModelProvider{v1alpha1.ModelProviderBedrock, v1alpha1.ModelProviderOpenAI} {
		m := anthropicModel(nil)
		m.Spec.Provider = p
		_, err := New(modelConfig()).Model(m, runtime.SecretKeyRef{Name: "s", Key: "k"})
		var ue *errs.UnsupportedError
		if !errors.As(err, &ue) {
			t.Errorf("provider %s: err = %v, want *errs.UnsupportedError", p, err)
		}
	}
}

func TestGenerateModelFieldConflict(t *testing.T) {
	m := anthropicModel(map[string]string{"guardrail": `"x"`, "guardrail.identifier": `"y"`})
	if _, err := New(modelConfig()).Model(m, runtime.SecretKeyRef{}); err == nil {
		t.Error("field that is both a value and an object: no error")
	}
}
