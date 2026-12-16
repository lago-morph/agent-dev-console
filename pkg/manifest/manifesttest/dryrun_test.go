//go:build envtest

package manifesttest_test

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lago-morph/agent-dev-console/pkg/contracttest/envtest"
	"github.com/lago-morph/agent-dev-console/pkg/manifest/manifesttest"
)

// TestGoldenDryRun applies every golden of generated manifests under pkg/
// and cmd/ (any testdata/*.golden.yaml: today the kagent adapter's agent,
// egress, inbound, the generator core's routing table, the ESO secret store,
// the Gateway API side routes and the worked example
// in cmd/adc-console) with a server-side dry-run
// to an API server with the pinned kagent, agentgateway, Gateway API and
// External Secrets CRDs (crds/, fetched by crds/fetch.sh). One API server
// serves all goldens.
func TestGoldenDryRun(t *testing.T) {
	cfg := envtest.Start(t, "crds")
	d, err := manifesttest.NewDryRunner(cfg)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	t.Run("goldens", func(t *testing.T) {
		const root = "../../.." // the repository root
		var files []string
		for _, dir := range []string{"pkg", "cmd"} {
			err := filepath.WalkDir(filepath.Join(root, dir), func(path string, e fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if !e.IsDir() && filepath.Base(filepath.Dir(path)) == "testdata" && strings.HasSuffix(path, ".golden.yaml") {
					files = append(files, path)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		}
		if len(files) == 0 {
			t.Fatal("no golden files under {pkg,cmd}/**/testdata")
		}
		for _, f := range files {
			name, _ := filepath.Rel(root, f)
			t.Run(name, func(t *testing.T) {
				b, err := os.ReadFile(f)
				if err != nil {
					t.Fatal(err)
				}
				docs, err := manifesttest.Documents(b)
				if err != nil {
					t.Fatal(err)
				}
				for i, doc := range docs {
					if err := d.Apply(ctx, doc); err != nil {
						t.Errorf("document %d rejected: %v\n%s", i+1, err, doc)
					}
				}
			})
		}
	})

	// The stage must fail on a broken golden: each of these is rejected.
	t.Run("rejects", func(t *testing.T) {
		for name, doc := range map[string]string{
			"unknown field": `
apiVersion: api.kagent.dev/v1alpha3
kind: ModelConfig
metadata: {name: broken, namespace: adc-runtime}
spec: {model: m, provider: Anthropic, anthropic: {baseUrl: "https://x", maxTokenz: 1}}`,
			"enum value": `
apiVersion: api.kagent.dev/v1alpha3
kind: ModelConfig
metadata: {name: broken, namespace: adc-runtime}
spec: {model: m, provider: NotAProvider}`,
			"wrong type": `
apiVersion: external-secrets.io/v1
kind: ExternalSecret
metadata: {name: broken, namespace: adc-system}
spec: {refreshInterval: 5, secretStoreRef: {kind: ClusterSecretStore, name: s}}`,
			"unknown kind": `
apiVersion: api.kagent.dev/v1alpha3
kind: NoSuchKind
metadata: {name: broken, namespace: adc-runtime}`,
		} {
			t.Run(name, func(t *testing.T) {
				if err := d.Apply(ctx, []byte(doc)); err == nil {
					t.Errorf("accepted:\n%s", doc)
				} else {
					t.Logf("rejected as expected: %v", err)
				}
			})
		}
	})
}
