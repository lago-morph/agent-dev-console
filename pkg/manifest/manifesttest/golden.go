// Package manifesttest holds the test helpers of the golden suites of
// generated manifests (docs/10 §3): golden files, and the server-side
// dry-run of every golden under pkg/ and cmd/ against the pinned CRDs (crds/).
package manifesttest

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/lago-morph/agent-dev-console/pkg/core"
)

var update = flag.Bool("update", false, "rewrite the golden files of generated manifests")

// Join returns the manifests as one multi-document YAML stream, in order,
// each document preceded by "---".
func Join(ms []core.Manifest) []byte {
	var b bytes.Buffer
	for _, m := range ms {
		b.WriteString("---\n")
		b.Write(m.Body)
	}
	return b.Bytes()
}

// Golden compares the manifests with the golden file testdata/<name>.golden.yaml
// of the calling package; with -update it rewrites the file instead.
func Golden(t *testing.T, name string, ms []core.Manifest) {
	t.Helper()
	path := filepath.Join("testdata", name+".golden.yaml")
	got := Join(ms)
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden file (run go test -update to create it): %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s differs from the generated manifests (go test -update rewrites it):\n--- got\n%s\n--- want\n%s", path, got, want)
	}
}
