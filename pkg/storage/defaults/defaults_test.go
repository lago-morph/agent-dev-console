package defaults_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"sigs.k8s.io/yaml"

	"github.com/lago-morph/agent-dev-console/pkg/authz"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/storage/defaults"
)

// shipped is the defaults block of docs/04 §9.1 (= docs/05 §2.2.1).
const shipped = `
defaults:
  worker:
    permissions: {adminEdit: false, adminConnect: false}
  prompt:
    permissions: {adminEdit: false, adminConnect: false}
  model:
    permissions: {adminEdit: true,  adminConnect: false}
  connection:
    permissions: {adminEdit: true,  adminConnect: false}
  gitrepository:
    permissions: {adminEdit: true,  adminConnect: false}
  credential:
    permissions: {adminEdit: true,  adminConnect: false}
  endpoint:
    permissions: {adminEdit: true,  adminConnect: false}
    internal: true
    external: false
`

func block(t *testing.T, doc string) map[string]any {
	t.Helper()
	var v struct {
		Defaults map[string]any `json:"defaults"`
	}
	if err := yaml.Unmarshal([]byte(doc), &v); err != nil {
		t.Fatal(err)
	}
	return v.Defaults
}

func TestParseShipped(t *testing.T) {
	d, err := defaults.Parse(block(t, shipped))
	if err != nil {
		t.Fatal(err)
	}
	edit := core.Flags{AdminEdit: true}
	want := authz.KindDefaults{
		core.KindWorker: {}, core.KindPrompt: {},
		core.KindModel: {Permissions: edit}, core.KindConnection: {Permissions: edit},
		core.KindGitRepository: {Permissions: edit}, core.KindCredential: {Permissions: edit},
		core.KindEndpoint: {Permissions: edit, Other: json.RawMessage(`{"external":false,"internal":true}`)},
	}
	if !reflect.DeepEqual(d, want) {
		t.Errorf("Parse = %+v\nwant %+v", d, want)
	}
	for _, k := range []core.Kind{core.KindModel, core.KindConnection, core.KindGitRepository, core.KindCredential, core.KindEndpoint} {
		if !d.AdminOnlyCreate(k) {
			t.Errorf("%s not admin-only", k)
		}
	}
	if f := defaults.Flags(d); len(f) != 7 || f[core.KindModel] != edit || f[core.KindWorker] != (core.Flags{}) {
		t.Errorf("Flags = %v", f)
	}
	// Not hard-coded: an installer may let users create Endpoints.
	d2, err := defaults.Parse(block(t, strings.Replace(shipped, "    permissions: {adminEdit: true,  adminConnect: false}\n    internal", "    permissions: {adminEdit: false, adminConnect: true}\n    internal", 1)))
	if err != nil || d2.AdminOnlyCreate(core.KindEndpoint) || d2[core.KindEndpoint].Permissions != (core.Flags{AdminConnect: true}) {
		t.Errorf("changed endpoint defaults: %+v %v", d2[core.KindEndpoint], err)
	}
}

func TestParseRejects(t *testing.T) {
	for _, tc := range []struct {
		name, from, to, key string
	}{
		{"unknown kind", "  prompt:\n", "  connector:\n    permissions: {adminEdit: true, adminConnect: false}\n  prompt:\n", "defaults.connector: not a console kind"},
		{"missing kind", "  prompt:\n    permissions: {adminEdit: false, adminConnect: false}\n", "", "defaults.prompt: missing"},
		{"non-boolean flag", "  model:\n    permissions: {adminEdit: true,", "  model:\n    permissions: {adminEdit: \"true\",", "defaults.model.permissions.adminEdit: must be a boolean"},
		{"missing flag", "  model:\n    permissions: {adminEdit: true,  adminConnect: false}", "  model:\n    permissions: {adminEdit: true}", "defaults.model.permissions.adminConnect: missing"},
		{"adminRelate default", "  model:\n    permissions: {adminEdit: true,", "  model:\n    permissions: {adminRelate: true, adminEdit: true,", "defaults.model.permissions.adminRelate: unknown flag"},
		{"missing permissions", "  worker:\n    permissions: {adminEdit: false, adminConnect: false}\n", "  worker: {}\n", "defaults.worker.permissions: missing"},
		{"bad Endpoint entry", "    internal: true", "    internal: yes-please", "defaults.endpoint.internal: must be a boolean"},
		{"unknown Endpoint entry", "    external: false", "    external: false\n    maxBodyBytes: 1024", "defaults.endpoint.maxBodyBytes: no such default"},
		{"other entry on a kind without any", "  prompt:\n", "  prompt:\n    internal: true\n", "defaults.prompt.internal: no such default"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := strings.Replace(shipped, tc.from, tc.to, 1)
			if doc == shipped {
				t.Fatal("replacement did not apply")
			}
			_, err := defaults.Parse(block(t, doc))
			if err == nil || !strings.Contains(err.Error(), tc.key) {
				t.Errorf("Parse error = %v, want one naming %q", err, tc.key)
			}
		})
	}
}

func TestApplyCreate(t *testing.T) {
	d, err := defaults.Parse(block(t, shipped))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		kind core.Kind
		spec string
		want string
	}{
		{"flags written explicitly", core.KindWorker, `{"description":"x"}`,
			`{"description":"x","permissions":{"adminConnect":false,"adminEdit":false}}`},
		{"kind default", core.KindModel, `{}`, `{"permissions":{"adminConnect":false,"adminEdit":true}}`},
		{"existing flag kept", core.KindModel, `{"permissions":{"adminEdit":false}}`,
			`{"permissions":{"adminConnect":false,"adminEdit":false}}`},
		{"Endpoint sides from the defaults", core.KindEndpoint, `{"type":"open"}`,
			`{"external":false,"internal":true,"permissions":{"adminConnect":false,"adminEdit":true},"type":"open"}`},
		{"Endpoint sides kept", core.KindEndpoint, `{"type":"open","internal":false,"external":true}`,
			`{"external":true,"internal":false,"permissions":{"adminConnect":false,"adminEdit":true},"type":"open"}`},
		{"no adminRelate", core.KindWorker, `{"modelRefs":[{"name":"m"}]}`,
			`{"modelRefs":[{"name":"m"}],"permissions":{"adminConnect":false,"adminEdit":false}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var spec map[string]any
			if err := json.Unmarshal([]byte(tc.spec), &spec); err != nil {
				t.Fatal(err)
			}
			if err := defaults.ApplyCreate(tc.kind, spec, d); err != nil {
				t.Fatal(err)
			}
			got, _ := json.Marshal(spec)
			if string(got) != tc.want {
				t.Errorf("got  %s\nwant %s", got, tc.want)
			}
		})
	}
	if err := defaults.ApplyCreate(core.KindWorker, map[string]any{"permissions": "x"}, d); err == nil {
		t.Error("non-object permissions accepted")
	}
	if err := defaults.ApplyCreate(core.KindWorker, map[string]any{}, authz.KindDefaults{}); err == nil {
		t.Error("missing kind accepted")
	}
}
