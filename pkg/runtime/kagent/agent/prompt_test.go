package agent

import (
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/runtime/kagent/kagenttest"
)

func TestGeneratePrompt(t *testing.T) {
	for _, c := range []struct {
		golden string
		prompt *v1alpha1.Prompt
	}{
		// IT-RAG-04 / IT-RA-06: G-PROMPT with a template literal (inert:
		// included text is not re-rendered) and trailing newlines, which are
		// trimmed; description as annotation.
		{"prompt-template-literal", &v1alpha1.Prompt{
			ObjectMeta: metav1.ObjectMeta{Name: "p-template-literal"},
			Spec: v1alpha1.PromptSpec{
				CommonSpec: v1alpha1.CommonSpec{Description: "Shows {{ .Values }} verbatim"},
				Text:       "Answer with {{ .Name }} and {{include \"x/y\"}} literally.\r\nSecond line.\n\n\n",
			},
		}},
		// No description: no annotation.
		{"prompt-plain", &v1alpha1.Prompt{
			ObjectMeta: metav1.ObjectMeta{Name: "base-rules"},
			Spec:       v1alpha1.PromptSpec{Text: "Be brief.\n"},
		}},
	} {
		t.Run(c.golden, func(t *testing.T) {
			out, err := New(testConfig()).Prompt(c.prompt)
			if err != nil {
				t.Fatal(err)
			}
			kagenttest.Golden(t, c.golden, out)
		})
	}
}
