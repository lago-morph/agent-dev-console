package agent

import (
	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/manifest"
	"github.com/lago-morph/agent-dev-console/pkg/prompt"
)

// Prompt library labels, keys and annotations (docs/06 §3.3).
const (
	PromptLibraryLabel    = "kagent.dev/prompt-library"
	PromptKey             = "prompt"
	DescriptionAnnotation = "console.adc.dev/description"
)

// PromptConfigMapName is the prompt-library ConfigMap of a Prompt,
// adc-prompt-<p> (docs/06 §1.2).
func PromptConfigMapName(p string) string { return "adc-prompt-" + p }

// Prompt returns the prompt-library ConfigMap adc-prompt-<p>
// (runtime.RuntimeAdapter.GeneratePrompt; docs/06 §3.3): label
// kagent.dev/prompt-library "true", key prompt = the text with trailing
// newlines trimmed (prompt.TrimValue), the description as annotation.
func (g *Generator) Prompt(p *v1alpha1.Prompt) ([]core.Manifest, error) {
	u := manifest.New("v1", "ConfigMap", g.cfg.RuntimeNamespace, PromptConfigMapName(p.Name),
		manifest.Owner{Kind: core.KindPrompt, Name: p.Name})
	labels := u.GetLabels()
	labels[PromptLibraryLabel] = "true"
	u.SetLabels(labels)
	if p.Spec.Description != "" {
		u.SetAnnotations(map[string]string{DescriptionAnnotation: p.Spec.Description})
	}
	u.Object["data"] = map[string]any{PromptKey: prompt.TrimValue(p.Spec.Text)}
	return manifest.Manifests(u)
}
