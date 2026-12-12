package contracttest

import (
	"bytes"
	"path"
	"testing"

	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
	"github.com/lago-morph/agent-dev-console/pkg/storage"
)

// StorageHarness is one StorageBackend under test.
type StorageHarness struct {
	Backend storage.StorageBackend
	// GitOpsPath is the Helm value gitops.path the codec was built with
	// (default "console/").
	GitOpsPath string
	// Objects are valid objects of the backend's own types, if possible one
	// per kind. At least one is required.
	Objects []storage.Object
	// Invalid maps a Decode error code (errs.CodeEnvelopeInvalid,
	// errs.CodeUnsupportedSchemaVersion, errs.CodeInvalidSpec) to manifests
	// in the backend's representation that must be rejected with that code.
	// Optional.
	Invalid map[string][][]byte
}

// kindPlurals are the directory names of docs/05 §8.1.
var kindPlurals = map[core.Kind]string{
	core.KindWorker:        "workers",
	core.KindModel:         "models",
	core.KindConnection:    "connections",
	core.KindGitRepository: "gitrepositories",
	core.KindPrompt:        "prompts",
	core.KindCredential:    "credentials",
	core.KindEndpoint:      "endpoints",
}

// StorageBackend is the contract suite of storage.StorageBackend and its
// storage.ObjectCodec (docs/04 §4.2.5, docs/05 §8.1, §10.1). It checks what
// holds for every backend; the representation of one backend (the ConfigMap
// envelope of docs/05 §2.0) is tested with that backend's own golden files.
//
// Not covered: ObjectCodec.Schema, which the interface does not declare
// (bead adc-mee); *errs.ValidationError from Encode (its input "has passed
// validation").
func StorageBackend(t *testing.T, h StorageHarness) {
	if h.Backend == nil || len(h.Objects) == 0 {
		t.Fatal("StorageHarness needs a Backend and at least one object")
	}
	codec := h.Backend.Codec()
	if codec == nil {
		t.Fatal("Backend.Codec() is nil")
	}

	t.Run("Backend", func(t *testing.T) {
		switch name := h.Backend.Name(); name {
		case "configmap":
			// docs/05 §10.1: the configmap backend has no server-side schema
			// validation.
			if h.Backend.Capabilities().ServerSideSchemaValidation {
				t.Error("the configmap backend reports ServerSideSchemaValidation")
			}
		case "crd", "kro", "crossplane":
		default:
			t.Errorf("Name() = %q, want configmap, crd, kro or crossplane", name)
		}
	})

	t.Run("Path", func(t *testing.T) {
		// <gitops.path>/<kind-plural-lowercase>/<object-id>.yaml, the same
		// for every backend (docs/05 §8.1).
		const id = "0f8fad5b-d9cb-469f-a165-70867728950e"
		for kind, plural := range kindPlurals {
			want := path.Join(h.GitOpsPath, plural, id+".yaml")
			if got := codec.Path(kind, id); got != want {
				t.Errorf("Path(%s, id) = %q, want %q", kind, got, want)
			}
		}
	})

	t.Run("SupportedSchemaVersions", func(t *testing.T) {
		for kind := range kindPlurals {
			if len(codec.SupportedSchemaVersions(kind)) == 0 {
				t.Errorf("SupportedSchemaVersions(%s) is empty", kind)
			}
		}
	})

	t.Run("EncodeIsDeterministic", func(t *testing.T) {
		for _, o := range h.Objects {
			a, err := codec.Encode(o)
			if err != nil {
				t.Fatalf("Encode(%s %s): %v", o.GetKind(), o.GetName(), err)
			}
			b, err := codec.Encode(o)
			if err != nil {
				t.Fatalf("Encode(%s %s) again: %v", o.GetKind(), o.GetName(), err)
			}
			if len(a) == 0 || !bytes.Equal(a, b) {
				t.Errorf("Encode(%s %s): two calls differ or are empty", o.GetKind(), o.GetName())
			}
		}
	})

	t.Run("RoundTrip", func(t *testing.T) {
		for _, o := range h.Objects {
			encoded, err := codec.Encode(o)
			if err != nil {
				t.Fatalf("Encode(%s %s): %v", o.GetKind(), o.GetName(), err)
			}
			decoded, err := codec.Decode(encoded)
			if err != nil {
				t.Fatalf("Decode(Encode(%s %s)): %v", o.GetKind(), o.GetName(), err)
			}
			if decoded.GetKind() != o.GetKind() || decoded.GetID() != o.GetID() || decoded.GetName() != o.GetName() {
				t.Errorf("round trip of %s %s (%s) gave %s %s (%s)",
					o.GetKind(), o.GetName(), o.GetID(), decoded.GetKind(), decoded.GetName(), decoded.GetID())
			}
			// The last supported version is the one written.
			versions := codec.SupportedSchemaVersions(o.GetKind())
			if len(versions) > 0 && decoded.GetSchemaVersion() != versions[len(versions)-1] {
				t.Errorf("%s %s was written with schema version %q, want the last supported one, %q",
					o.GetKind(), o.GetName(), decoded.GetSchemaVersion(), versions[len(versions)-1])
			}
			// Decode applies defaults, so the first encoding may gain fields;
			// after that the canonical form is a fixed point.
			second, err := codec.Encode(decoded)
			if err != nil {
				t.Fatalf("Encode(Decode(...)) of %s %s: %v", o.GetKind(), o.GetName(), err)
			}
			again, err := codec.Decode(second)
			if err != nil {
				t.Fatalf("second Decode of %s %s: %v", o.GetKind(), o.GetName(), err)
			}
			third, err := codec.Encode(again)
			if err != nil {
				t.Fatalf("third Encode of %s %s: %v", o.GetKind(), o.GetName(), err)
			}
			if !bytes.Equal(second, third) {
				t.Errorf("%s %s: encoding a decoded object is not stable:\n%s\n---\n%s", o.GetKind(), o.GetName(), second, third)
			}
		}
	})

	t.Run("DecodeRejectsWhatIsNoManifest", func(t *testing.T) {
		for name, manifest := range map[string][]byte{
			"empty":     nil,
			"not YAML":  []byte("\x00\x01{{ not a manifest"),
			"YAML list": []byte("- a\n- b\n"),
		} {
			_, err := codec.Decode(manifest)
			v := typedErr[*errs.ValidationError](t, err)
			if !hasFieldCode(v, errs.CodeEnvelopeInvalid, errs.CodeUnsupportedSchemaVersion, errs.CodeInvalidSpec) {
				t.Errorf("%s: field codes %v, want EnvelopeInvalid, UnsupportedSchemaVersion or InvalidSpec", name, v.Fields)
			}
		}
	})

	t.Run("DecodeRejectsInvalidManifests", func(t *testing.T) {
		for code, manifests := range h.Invalid {
			for i, manifest := range manifests {
				_, err := codec.Decode(manifest)
				v := typedErr[*errs.ValidationError](t, err)
				if !hasFieldCode(v, code) {
					t.Errorf("%s manifest #%d: field codes %v", code, i, v.Fields)
				}
			}
		}
	})
}

func hasFieldCode(v *errs.ValidationError, codes ...string) bool {
	for _, f := range v.Fields {
		for _, c := range codes {
			if f.Code == c {
				return true
			}
		}
	}
	return false
}
