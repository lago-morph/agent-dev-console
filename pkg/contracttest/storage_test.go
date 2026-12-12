package contracttest_test

import (
	"encoding/json"
	"path"
	"strings"
	"testing"

	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/lago-morph/agent-dev-console/pkg/contracttest"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
	"github.com/lago-morph/agent-dev-console/pkg/storage"
)

// testBackend is a minimal StorageBackend that exists only to run the storage
// suite in this package: one JSON document per object. It is not a fake for
// other packages; the configmap backend runs the suite in its own package.
type testBackend struct{}

type testObject struct {
	Kind          core.Kind         `json:"kind"`
	ID            string            `json:"id"`
	Name          string            `json:"name"`
	SchemaVersion string            `json:"schemaVersion"`
	Annotations   map[string]string `json:"annotations,omitempty"`
	Spec          map[string]any    `json:"spec"`
}

func (o *testObject) GetKind() core.Kind                { return o.Kind }
func (o *testObject) GetID() string                     { return o.ID }
func (o *testObject) GetName() string                   { return o.Name }
func (o *testObject) GetSchemaVersion() string          { return o.SchemaVersion }
func (o *testObject) GetAnnotations() map[string]string { return o.Annotations }
func (o *testObject) SpecAny() any                      { return o.Spec }

func (testBackend) Name() string                                      { return "crd" }
func (b testBackend) Codec() storage.ObjectCodec                      { return b }
func (testBackend) Capabilities() storage.BackendCapabilities         { return storage.BackendCapabilities{} }
func (testBackend) RequiredClusterObjects() []schema.GroupVersionKind { return nil }
func (testBackend) SupportedSchemaVersions(core.Kind) []string        { return []string{"v1alpha1"} }

func (testBackend) Path(kind core.Kind, id string) string {
	plural := strings.ToLower(string(kind)) + "s"
	if kind == core.KindGitRepository {
		plural = "gitrepositories"
	}
	return path.Join("console", plural, id+".yaml")
}

func (testBackend) Encode(obj storage.Object) ([]byte, error) {
	return json.Marshal(&testObject{
		Kind: obj.GetKind(), ID: obj.GetID(), Name: obj.GetName(), SchemaVersion: "v1alpha1",
		Annotations: obj.GetAnnotations(), Spec: obj.SpecAny().(map[string]any),
	})
}

func (testBackend) Decode(manifest []byte) (storage.Object, error) {
	invalid := func(code, msg string) error {
		return &errs.ValidationError{Fields: []errs.FieldError{{Code: code, Message: msg}}}
	}
	var o testObject
	if err := json.Unmarshal(manifest, &o); err != nil {
		return nil, invalid(errs.CodeEnvelopeInvalid, err.Error())
	}
	if o.SchemaVersion != "v1alpha1" {
		return nil, invalid(errs.CodeUnsupportedSchemaVersion, o.SchemaVersion)
	}
	if o.Spec == nil {
		return nil, invalid(errs.CodeInvalidSpec, "no spec")
	}
	// A default applied on Decode (as the FR-011 flag defaults are).
	if _, ok := o.Spec["permissions"]; !ok {
		o.Spec["permissions"] = map[string]any{"adminEdit": false}
	}
	return &o, nil
}

func TestStorageBackendSuite(t *testing.T) {
	var objects []storage.Object
	for _, kind := range []core.Kind{
		core.KindWorker, core.KindModel, core.KindConnection, core.KindGitRepository,
		core.KindPrompt, core.KindCredential, core.KindEndpoint,
	} {
		objects = append(objects, &testObject{
			Kind: kind, ID: "0f8fad5b-d9cb-469f-a165-70867728950e", Name: "sample",
			Spec: map[string]any{"description": "a " + string(kind)},
		})
	}
	contracttest.StorageBackend(t, contracttest.StorageHarness{
		Backend:    testBackend{},
		GitOpsPath: "console/",
		Objects:    objects,
		Invalid: map[string][][]byte{
			errs.CodeUnsupportedSchemaVersion: {[]byte(`{"kind":"Prompt","schemaVersion":"v9","spec":{}}`)},
			errs.CodeInvalidSpec:              {[]byte(`{"kind":"Prompt","schemaVersion":"v1alpha1"}`)},
		},
	})
}
