package configmap_test

import (
	"bufio"
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
)

// TestDecodeInvalidFixtures decodes every file of testdata/invalid (one per
// rule, docs/10 §6.1) and expects InvalidSpec at the path named in the
// file's "# path:" line; a rule code other than InvalidSpec ("# code:") is
// at the start of the message.
func TestDecodeInvalidFixtures(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("testdata", "invalid", "*.yaml"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no fixtures: %v", err)
	}
	codec := newBackend().Codec()
	for _, file := range files {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var path, code string
		sc := bufio.NewScanner(bytes.NewReader(b))
		for sc.Scan() {
			if v, ok := strings.CutPrefix(sc.Text(), "# path: "); ok {
				path = v
			}
			if v, ok := strings.CutPrefix(sc.Text(), "# code: "); ok {
				code = v
			}
		}
		name := filepath.Base(file)
		_, err = codec.Decode(b)
		var v *errs.ValidationError
		if !errors.As(err, &v) {
			t.Errorf("%s: error %v, want *errs.ValidationError", name, err)
			continue
		}
		found := false
		for _, f := range v.Fields {
			if f.Code == errs.CodeInvalidSpec && f.Path == path &&
				(code == errs.CodeInvalidSpec || strings.HasPrefix(f.Message, code+": ")) {
				found = true
			}
		}
		if !found {
			t.Errorf("%s: fields %+v, want InvalidSpec (%s) at %s", name, v.Fields, code, path)
		}
	}
}
