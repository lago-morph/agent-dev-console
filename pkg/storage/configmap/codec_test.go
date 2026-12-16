package configmap_test

import (
	"bytes"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/contracttest"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
	"github.com/lago-morph/agent-dev-console/pkg/storage"
	"github.com/lago-morph/agent-dev-console/pkg/storage/configmap"
)

var update = flag.Bool("update", false, "rewrite the golden files")

func goldenPath(name string) string { return filepath.Join("testdata", "golden", name+".yaml") }

func sortedNames(m map[string]*storage.Record) []string {
	names := make([]string, 0, len(m))
	for n := range m {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// IT-CODEC-01: one golden per fixture object, also from differently ordered
// input maps.
func TestEncodeGolden(t *testing.T) {
	codec := newBackend().Codec()
	ab, ba := fixtures(modelFieldsAB), fixtures(modelFieldsBA)
	for _, name := range sortedNames(ab) {
		got, err := codec.Encode(ab[name])
		if err != nil {
			t.Fatalf("%s: Encode: %v", name, err)
		}
		other, err := codec.Encode(ba[name])
		if err != nil {
			t.Fatalf("%s: Encode (other order): %v", name, err)
		}
		if !bytes.Equal(got, other) {
			t.Errorf("%s: encoding depends on map order:\n%s\n---\n%s", name, got, other)
		}
		if *update {
			if err := os.MkdirAll(filepath.Dir(goldenPath(name)), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(goldenPath(name), got, 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		want, err := os.ReadFile(goldenPath(name))
		if err != nil {
			t.Fatalf("%s: %v (run with -update)", name, err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s: Encode differs from %s:\n%s", name, goldenPath(name), got)
		}
	}
}

// serverFieldsObject is a storage.Object built from a v1alpha1 root object
// that carries server fields; the codec must not write them.
type serverFieldsObject struct{ w *v1alpha1.Worker }

func (o serverFieldsObject) GetKind() core.Kind                { return core.KindWorker }
func (o serverFieldsObject) GetID() string                     { return o.w.Labels[v1alpha1.LabelID] }
func (o serverFieldsObject) GetName() string                   { return o.w.Name }
func (o serverFieldsObject) GetSchemaVersion() string          { return storage.SchemaV1Alpha1 }
func (o serverFieldsObject) GetAnnotations() map[string]string { return o.w.Annotations }
func (o serverFieldsObject) SpecAny() any                      { return o.w.Spec }

// IT-CODEC-02.
func TestEncodeStripsServerFields(t *testing.T) {
	now := metav1.Now()
	w := &v1alpha1.Worker{
		ObjectMeta: metav1.ObjectMeta{
			Name: "review", UID: "uid-1", ResourceVersion: "42", Generation: 7,
			Finalizers: []string{"x/y"}, DeletionTimestamp: &now,
			ManagedFields: []metav1.ManagedFieldsEntry{{Manager: "kubectl"}},
			Labels:        map[string]string{v1alpha1.LabelID: idWorker},
			Annotations:   map[string]string{"status": "x"},
		},
		Spec: *fixtures(modelFieldsAB)["worker"].Spec.(*v1alpha1.WorkerSpec),
	}
	out, err := newBackend().Codec().Encode(serverFieldsObject{w})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"uid", "resourceVersion", "generation", "finalizers", "managedFields", "deletionTimestamp", "status"} {
		if bytes.Contains(out, []byte(s)) {
			t.Errorf("output contains %q:\n%s", s, out)
		}
	}
	want, err := os.ReadFile(goldenPath("worker"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out, want) {
		t.Errorf("output differs from the worker golden:\n%s", out)
	}
}

// IT-CODEC-03 as a table over the fixture objects: Decode(Encode(x)) equals
// x (the fixtures carry all defaults), and Encode(Decode(b)) == b for every
// golden. (modelFieldsBA has its JSON object keys sorted, the canonical form.)
func TestRoundTrip(t *testing.T) {
	codec := newBackend().Codec()
	objs := fixtures(modelFieldsBA)
	for _, name := range sortedNames(objs) {
		o := objs[name]
		b, err := codec.Encode(o)
		if err != nil {
			t.Fatal(err)
		}
		d, err := codec.Decode(b)
		if err != nil {
			t.Fatalf("%s: Decode: %v", name, err)
		}
		r := d.(*storage.Record)
		if r.Kind != o.Kind || r.ID != o.ID || r.Name != o.Name || r.SchemaVersion != storage.SchemaV1Alpha1 {
			t.Errorf("%s: envelope %+v", name, r)
		}
		if !reflect.DeepEqual(r.Spec, o.Spec) {
			t.Errorf("%s: spec\n%#v\nwant\n%#v", name, r.Spec, o.Spec)
		}
		golden, err := os.ReadFile(goldenPath(name))
		if err != nil {
			t.Fatal(err)
		}
		d2, err := codec.Decode(golden)
		if err != nil {
			t.Fatalf("%s: Decode(golden): %v", name, err)
		}
		again, err := codec.Encode(d2)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(again, golden) {
			t.Errorf("%s: Encode(Decode(golden)) differs:\n%s", name, again)
		}
	}
	// Empty lists, absent optional fields and Unicode text.
	p := rec(core.KindPrompt, idPrompt, "unicode", &v1alpha1.PromptSpec{
		CommonSpec: v1alpha1.CommonSpec{Permissions: perms(false, true), Description: "Grüße ✓"},
		Text:       "  leading spaces\ttab\nzweite Zeile — ✓\n",
	})
	w := rec(core.KindWorker, idWorker, "empty", &v1alpha1.WorkerSpec{
		CommonSpec: v1alpha1.CommonSpec{Permissions: perms(false, false)}, ModelRefs: []v1alpha1.WorkerRef{},
	})
	for _, o := range []*storage.Record{p, w} {
		b, err := codec.Encode(o)
		if err != nil {
			t.Fatal(err)
		}
		d, err := codec.Decode(b)
		if err != nil {
			t.Fatalf("%s: %v\n%s", o.Name, err, b)
		}
		want := o.Spec
		if o == w {
			// An empty list and an absent one are the same stored value.
			want = &v1alpha1.WorkerSpec{CommonSpec: v1alpha1.CommonSpec{Permissions: perms(false, false)}}
		}
		if !reflect.DeepEqual(d.SpecAny(), want) {
			t.Errorf("%s: spec %#v, want %#v", o.Name, d.SpecAny(), want)
		}
	}
}

func envelope(kind, lower, id, specYAML string) string {
	return `apiVersion: v1
kind: ConfigMap
metadata:
  name: ` + lower + `.` + id + `
  namespace: adc-system
  labels:
    console.adc.dev/managed: "true"
    console.adc.dev/kind: ` + lower + `
    console.adc.dev/id: ` + id + `
    console.adc.dev/name: sample
  annotations:
    console.adc.dev/kind: ` + kind + `
    console.adc.dev/schema-version: v1alpha1
data:
  spec.yaml: |
` + indent(specYAML)
}

func indent(s string) string {
	var b strings.Builder
	for _, l := range strings.Split(strings.TrimSuffix(s, "\n"), "\n") {
		b.WriteString("    " + l + "\n")
	}
	return b.String()
}

// IT-CODEC-04: missing flags read with the configured kind defaults; nothing
// else is defaulted except the Credential valueVersion schema default.
func TestDecodeDefaults(t *testing.T) {
	variantK := shippedFlags()
	variantK[core.KindWorker] = core.Flags{AdminEdit: true, AdminConnect: true}
	variantK[core.KindModel] = core.Flags{}
	for _, tc := range []struct {
		name  string
		flags map[core.Kind]core.Flags
	}{{"shipped", shippedFlags()}, {"variant K", variantK}} {
		b, err := configmap.New(configmap.Options{Namespace: namespace, Flags: tc.flags})
		if err != nil {
			t.Fatal(err)
		}
		specs := map[core.Kind]string{
			core.KindWorker:        "description: w\n",
			core.KindModel:         "provider: anthropic\nmodelId: claude-haiku-5-5\nbaseUrl: https://api.anthropic.com\nsecretRef: {name: s, key: k}\n",
			core.KindConnection:    "egress: {origins: [{name: a, origin: 'https://a.example.com'}]}\n",
			core.KindGitRepository: "url: https://github.com/a/b\n",
			core.KindPrompt:        "text: hi\n",
			core.KindCredential:    "type: generic\nsource: {remoteRef: {storeRef: {kind: ClusterSecretStore, name: v}, key: k}}\n",
			core.KindEndpoint:      "type: open\n",
		}
		for _, kind := range storage.Kinds {
			o, err := b.Codec().Decode([]byte(envelope(string(kind), storage.KindLower(kind), idWorker, specs[kind])))
			if err != nil {
				t.Fatalf("%s %s: %v", tc.name, kind, err)
			}
			got := permsOf(o.SpecAny())
			want := tc.flags[kind]
			if got.AdminEdit == nil || got.AdminConnect == nil || *got.AdminEdit != want.AdminEdit || *got.AdminConnect != want.AdminConnect {
				t.Errorf("%s %s: flags %+v, want %+v", tc.name, kind, got, want)
			}
			switch s := o.SpecAny().(type) {
			case *v1alpha1.EndpointSpec:
				if s.Internal || s.External {
					t.Errorf("%s: Endpoint sides were defaulted by the codec", tc.name)
				}
			case *v1alpha1.ModelSpec:
				if s.Fields != nil {
					t.Errorf("%s: Model fields were defaulted: %v", tc.name, s.Fields)
				}
			case *v1alpha1.CredentialSpec:
				if s.ValueVersion != 1 {
					t.Errorf("%s: valueVersion %d, want the schema default 1", tc.name, s.ValueVersion)
				}
			}
		}
	}
	// A flag that is present is kept, even if it differs from the default.
	o, err := newBackend().Codec().Decode([]byte(envelope("Model", "model", idModel,
		"permissions: {adminEdit: false}\nprovider: anthropic\nmodelId: m\nbaseUrl: https://a\nsecretRef: {name: s, key: k}\n")))
	if err != nil {
		t.Fatal(err)
	}
	if p := permsOf(o.SpecAny()); *p.AdminEdit || *p.AdminConnect {
		t.Errorf("flags %+v", p)
	}
}

func permsOf(spec any) v1alpha1.Permissions {
	return reflect.ValueOf(spec).Elem().FieldByName("CommonSpec").FieldByName("Permissions").Interface().(v1alpha1.Permissions)
}

func wantField(t *testing.T, name string, err error, code, path string) {
	t.Helper()
	var v *errs.ValidationError
	if !errors.As(err, &v) {
		t.Errorf("%s: error %v, want *errs.ValidationError", name, err)
		return
	}
	for _, f := range v.Fields {
		if f.Code == code && f.Path == path {
			return
		}
	}
	t.Errorf("%s: fields %+v, want %s at %q", name, v.Fields, code, path)
}

const promptSpec = "text: hi\n"

// IT-CODEC-05.
func TestDecodeEnvelopeErrors(t *testing.T) {
	good := envelope("Prompt", "prompt", idPrompt, promptSpec)
	if _, err := newBackend().Codec().Decode([]byte(good)); err != nil {
		t.Fatalf("base manifest: %v", err)
	}
	for _, tc := range []struct{ name, manifest, path string }{
		{"not a ConfigMap", strings.Replace(good, "kind: ConfigMap", "kind: Secret", 1), "kind"},
		{"missing kind annotation", strings.Replace(good, "    console.adc.dev/kind: Prompt\n", "", 1), "metadata.annotations.console.adc.dev/kind"},
		{"label/annotation kind mismatch", strings.Replace(good, "console.adc.dev/kind: prompt", "console.adc.dev/kind: worker", 1), "metadata.labels.console.adc.dev/kind"},
		{"name is not <kind>.<id>", strings.Replace(good, "name: prompt."+idPrompt, "name: prompt.base-rules", 1), "metadata.name"},
		{"id not a UUID", strings.ReplaceAll(good, idPrompt, "base-rules"), "metadata.labels.console.adc.dev/id"},
		{"two data keys", good + "  other: x\n", "data.other"},
		{"binaryData", good + "binaryData:\n  a: eA==\n", "binaryData"},
		{"status.yaml key", good + "  status.yaml: |\n    ok: true\n", "data.status.yaml"},
		{"status", good + "status: {}\n", "status"},
		{"missing managed label", strings.Replace(good, "    console.adc.dev/managed: \"true\"\n", "", 1), "metadata.labels.console.adc.dev/managed"},
		{"managed label not true", strings.Replace(good, `managed: "true"`, `managed: "false"`, 1), "metadata.labels.console.adc.dev/managed"},
		{"missing name label", strings.Replace(good, "    console.adc.dev/name: sample\n", "", 1), "metadata.labels.console.adc.dev/name"},
		{"other namespace", strings.Replace(good, "namespace: adc-system", "namespace: default", 1), "metadata.namespace"},
		{"server field", strings.Replace(good, "  namespace:", "  uid: x\n  namespace:", 1), "metadata.uid"},
		{"unknown kind", strings.Replace(good, "console.adc.dev/kind: Prompt", "console.adc.dev/kind: Connector", 1), "metadata.annotations.console.adc.dev/kind"},
	} {
		_, err := newBackend().Codec().Decode([]byte(tc.manifest))
		wantField(t, tc.name, err, errs.CodeEnvelopeInvalid, tc.path)
	}
}

// IT-CODEC-06 (the parts without per-kind validation rules).
func TestDecodeSchemaVersionAndTypeErrors(t *testing.T) {
	codec := newBackend().Codec()
	_, err := codec.Decode([]byte(strings.Replace(envelope("Prompt", "prompt", idPrompt, promptSpec), "schema-version: v1alpha1", "schema-version: v9", 1)))
	wantField(t, "v9", err, errs.CodeUnsupportedSchemaVersion, "metadata.annotations.console.adc.dev/schema-version")
	_, err = codec.Decode([]byte(envelope("Prompt", "prompt", idPrompt, "text: hi\npermissions: {adminEdit: \"ture\"}\n")))
	wantField(t, "adminEdit ture", err, errs.CodeInvalidSpec, "spec.permissions.adminEdit")
	_, err = codec.Decode([]byte(envelope("Prompt", "prompt", idPrompt, "text: hi\nsurprise: 1\n")))
	wantField(t, "unknown field", err, errs.CodeInvalidSpec, "spec.surprise")
	_, err = codec.Decode([]byte(envelope("Prompt", "prompt", idPrompt, "- a\n")))
	wantField(t, "spec not a mapping", err, errs.CodeInvalidSpec, "spec")
}

// IT-CODEC-12: withdrawn fields are rejected as unknown, naming the field.
func TestDecodeWithdrawnFields(t *testing.T) {
	model := "provider: anthropic\nmodelId: m\nbaseUrl: https://a\nsecretRef: {name: s, key: k}\n"
	conn := "egress:\n  origins:\n  - name: a\n    origin: https://a.example.com\n"
	repo := "url: https://github.com/a/b\n"
	cred := "type: generic\nsource:\n  remoteRef:\n    storeRef: {kind: ClusterSecretStore, name: v}\n    key: k\n"
	for _, tc := range []struct{ kind, spec, path string }{
		{"Worker", "invocationMode: sync\n", "spec.invocationMode"},
		{"Worker", "runtime: {harnessProfile: x}\n", "spec.runtime"},
		{"Worker", "connectionRefs:\n- id: " + idConnection + "\n  inbound: true\n", "spec.connectionRefs[0].inbound"},
		{"Worker", "connectionRefs:\n- id: " + idConnection + "\n  outbound: true\n", "spec.connectionRefs[0].outbound"},
		{"Connection", conn + "inbound: {}\n", "spec.inbound"},
		{"Connection", conn + "template: {name: github}\n", "spec.template"},
		{"Connection", "egress:\n  origins:\n  - name: a\n    origin: https://a.example.com\n    rules:\n    - id: r\n      name: x\n      path: /\n      methods: [GET]\n", "spec.egress.origins[0].rules[0].name"},
		{"Connection", "egress:\n  origins:\n  - name: a\n    origin: https://a.example.com\n    rules:\n    - id: r\n      pathMatch: Exact\n      path: /\n      methods: [GET]\n", "spec.egress.origins[0].rules[0].pathMatch"},
		{"Connection", "egress:\n  origins:\n  - name: a\n    origin: https://a.example.com\n    rules:\n    - id: r\n      path: /\n      methods: [GET]\n      credentialBinding: {}\n", "spec.egress.origins[0].rules[0].credentialBinding"},
		{"Connection", conn + "tls: {caBundleRef: {id: x}}\n", "spec.tls"},
		{"GitRepository", repo + "accessMode: read\n", "spec.accessMode"},
		{"GitRepository", repo + "branchPrefix: x\n", "spec.branchPrefix"},
		{"GitRepository", repo + "defaultBranch: main\n", "spec.defaultBranch"},
		{"GitRepository", repo + "credentialRef: {id: " + idCredential + "}\n", "spec.credentialRef"},
		{"GitRepository", repo + "egress: {}\n", "spec.egress"},
		{"GitRepository", repo + "cloneInstructions: {directory: /x}\n", "spec.cloneInstructions"},
		{"Model", model + "reasoning: true\n", "spec.reasoning"},
		{"Model", model + "effort: high\n", "spec.effort"},
		{"Model", model + "endpoint: https://x\n", "spec.endpoint"},
		{"Endpoint", "type: open\ngenerateCredential: true\n", "spec.generateCredential"},
		{"Endpoint", "type: open\nmaxConcurrentInvocations: 3\n", "spec.maxConcurrentInvocations"},
		{"Credential", "type: generic\nsource:\n  type: existing\n  remoteRef: {storeRef: {kind: ClusterSecretStore, name: v}, key: k}\n", "spec.source.type"},
		{"Credential", "type: generic\nsource:\n  remoteRef: {storeRef: {kind: ClusterSecretStore, name: v}, key: k, version: '2'}\n", "spec.source.remoteRef.version"},
		{"Credential", "type: generic\nsource:\n  remoteRef: {storeRef: {kind: ClusterSecretStore, name: v}, key: k, properties: [a]}\n", "spec.source.remoteRef.properties"},
		{"Credential", cred + "rotation: {}\n", "spec.rotation"},
		{"Credential", cred + "generation: {}\n", "spec.generation"},
		{"Prompt", "text: hi\nformat: markdown\n", "spec.format"},
		{"Worker", "permissions: {adminRelate: true}\n", "spec.permissions.adminRelate"},
		{"Endpoint", "type: open\npermissions: {adminRelate: true}\n", "spec.permissions.adminRelate"},
	} {
		_, err := newBackend().Codec().Decode([]byte(envelope(tc.kind, strings.ToLower(tc.kind), idWorker, tc.spec)))
		wantField(t, tc.kind+" "+tc.path, err, errs.CodeInvalidSpec, tc.path)
	}
}

// IT-CODEC-08 (configmap part): the path is the id, so a rename does not
// change it.
func TestPathStableAcrossRename(t *testing.T) {
	codec := newBackend().Codec()
	o := fixtures(modelFieldsAB)["prompt"]
	before := codec.Path(o.Kind, o.ID)
	if before != "console/prompts/"+idPrompt+".yaml" {
		t.Errorf("Path = %q", before)
	}
	renamed := *o
	renamed.Name = "renamed"
	b, err := codec.Encode(&renamed)
	if err != nil {
		t.Fatal(err)
	}
	d, err := codec.Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	if d.GetID() != o.ID || d.GetName() != "renamed" || codec.Path(d.GetKind(), d.GetID()) != before {
		t.Errorf("rename changed id or path: %s %s", d.GetID(), codec.Path(d.GetKind(), d.GetID()))
	}
	if !bytes.Contains(b, []byte("name: prompt."+idPrompt)) {
		t.Errorf("ConfigMap name changed on rename:\n%s", b)
	}
}

func TestNewRejectsMissingDefaults(t *testing.T) {
	f := shippedFlags()
	delete(f, core.KindEndpoint)
	if _, err := configmap.New(configmap.Options{Namespace: namespace, Flags: f}); err == nil || !strings.Contains(err.Error(), "defaults.endpoint.permissions") {
		t.Errorf("err = %v", err)
	}
	if _, err := configmap.New(configmap.Options{Flags: shippedFlags()}); err == nil {
		t.Error("empty namespace accepted")
	}
}

// The StorageBackend contract suite (docs/10 §2, Contract tier) against the
// real backend.
func TestStorageBackendContract(t *testing.T) {
	var objs []storage.Object
	all := fixtures(modelFieldsAB)
	for _, name := range sortedNames(all) {
		objs = append(objs, all[name])
	}
	contracttest.StorageBackend(t, contracttest.StorageHarness{
		Backend:    newBackend(),
		GitOpsPath: "console/",
		Objects:    objs,
		Invalid: map[string][][]byte{
			errs.CodeEnvelopeInvalid:          {[]byte("apiVersion: v1\nkind: Secret\n")},
			errs.CodeUnsupportedSchemaVersion: {[]byte(strings.Replace(envelope("Prompt", "prompt", idPrompt, promptSpec), "v1alpha1", "v9", 1))},
			errs.CodeInvalidSpec:              {[]byte(envelope("Prompt", "prompt", idPrompt, "text: hi\nformat: md\n"))},
		},
	})
}

// The kubebuilder defaults of the Connection credential binding are applied
// on decode.
func TestDecodeBindingDefaults(t *testing.T) {
	o, err := newBackend().Codec().Decode([]byte(envelope("Connection", "connection", idConnection,
		"egress: {origins: [{name: a, origin: 'https://a.example.com'}]}\ncredential: {secretRef: {name: s, key: k}}\n")))
	if err != nil {
		t.Fatal(err)
	}
	b := o.SpecAny().(*v1alpha1.ConnectionSpec).Credential
	if b.In != "header" || b.Name != "Authorization" || b.Format != "Bearer {{value}}" {
		t.Errorf("binding %+v", b)
	}
}

// The same defaults apply to each origin's credential binding (docs/00
// §31); an origin without a credential stays without one.
func TestDecodeOriginBindingDefaults(t *testing.T) {
	o, err := newBackend().Codec().Decode([]byte(envelope("Connection", "connection", idConnection,
		"egress: {origins: [{name: a, origin: 'https://a.example.com', credential: {secretRef: {name: s, key: k}}}, {name: b, origin: 'https://b.example.com'}]}\n")))
	if err != nil {
		t.Fatal(err)
	}
	origins := o.SpecAny().(*v1alpha1.ConnectionSpec).Egress.Origins
	if b := origins[0].Credential; b == nil || b.In != "header" || b.Name != "Authorization" || b.Format != "Bearer {{value}}" {
		t.Errorf("binding %+v", b)
	}
	if origins[1].Credential != nil {
		t.Errorf("origin b got a credential %+v", origins[1].Credential)
	}
}
