package api

import (
	"strings"
	"testing"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
	"github.com/lago-morph/agent-dev-console/pkg/storage/validate"
)

// The per-kind save rules at the HTTP boundary (adc-b1y.5): the rules are
// pkg/storage/validate's (C1); these tests prove that the API runs them on
// every save and reports their codes and field paths.

// saveCase is one write and its expected outcome: status 201/200, or 422
// with code at path ("" = any path).
type saveCase struct {
	name, method, path, body string
	status                   int
	code, field              string
}

func runSaves(t *testing.T, h *harness, cases []saveCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			head := h.headCommit()
			r := h.write(c.method, c.path, c.body, "", asBob)
			if r.StatusCode != c.status {
				t.Fatalf("status %d, want %d: %s", r.StatusCode, c.status, r.body)
			}
			if c.status != 422 {
				return
			}
			if p := r.problem(t); !hasFieldCode(p, c.code, c.field) {
				t.Errorf("want %s at %q, got %s", c.code, c.field, mustJSON(t, p.FieldErrors))
			}
			if h.headCommit() != head {
				t.Error("a rejected write committed")
			}
		})
	}
}

func modelBody(name, extra string) string {
	return `{"metadata":{"name":"` + name + `"},"spec":{"provider":"anthropic","modelId":"claude-sonnet-4-5"` + extra + `}}`
}

// TestWorkerZeroModels is IT-API-16 (save part): a Worker with no Models and
// one with Models and no subscriptions are created without any flag.
func TestWorkerZeroModels(t *testing.T) {
	h := newHarness(t)
	createAll(t, h)
	runSaves(t, h, []saveCase{
		{"no models", "POST", "/api/v1/workers", `{"metadata":{"name":"w0"},"spec":{"modelRefs":[]}}`, 201, "", ""},
		{"no subscriptions", "POST", "/api/v1/workers", `{"metadata":{"name":"w1"},"spec":{"modelRefs":[{"name":"alpha"}],"endpointRefs":[]}}`, 201, "", ""},
	})
}

// TestConnectionRules is IT-API-17: Connection origins and rules
// (DM-INV-17, DM-INV-19), the shared Connection / GitRepository name space
// (DM-INV-04), and the console-assigned rule id kept across an update.
func TestConnectionRules(t *testing.T) {
	h := newHarness(t)
	createAll(t, h)
	conn := func(name, origins string) string {
		return `{"metadata":{"name":"` + name + `"},"spec":{"egress":{"origins":[` + origins + `]}}}`
	}
	const ok = `{"name":"a","origin":"https://echo-a.test","rules":[{"path":"/items","methods":["GET"]}]}`
	runSaves(t, h, []saveCase{
		{"http origin", "POST", "/api/v1/connections", conn("c1", `{"name":"a","origin":"http://echo-a.test","rules":[]}`), 422, errs.CodeInvalidSpec, "spec.egress.origins[0].origin"},
		{"origin name twice", "POST", "/api/v1/connections", conn("c1", ok+`,{"name":"a","origin":"https://echo-b.test","rules":[]}`), 422, errs.CodeInvalidSpec, "spec.egress.origins[1].name"},
		{"origin URL twice", "POST", "/api/v1/connections", conn("c1", ok+`,{"name":"b","origin":"https://echo-a.test","rules":[]}`), 422, errs.CodeInvalidSpec, "spec.egress.origins[1].origin"},
		{"trailing slash", "POST", "/api/v1/connections", conn("c1", `{"name":"a","origin":"https://echo-a.test","rules":[{"path":"/items/","methods":["GET"]}]}`), 422, errs.CodeInvalidSpec, "spec.egress.origins[0].rules[0].path"},
		{"no methods", "POST", "/api/v1/connections", conn("c1", `{"name":"a","origin":"https://echo-a.test","rules":[{"path":"/items","methods":[]}]}`), 422, errs.CodeInvalidSpec, "spec.egress.origins[0].rules[0].methods"},
		{"method twice", "POST", "/api/v1/connections", conn("c1", `{"name":"a","origin":"https://echo-a.test","rules":[{"path":"/items","methods":["GET","GET"]}]}`), 422, errs.CodeInvalidSpec, ""},
		{"rule id twice", "POST", "/api/v1/connections", conn("c1", `{"name":"a","origin":"https://echo-a.test","rules":[{"id":"x","path":"/a","methods":["GET"]},{"id":"x","path":"/b","methods":["GET"]}]}`), 422, errs.CodeInvalidSpec, "spec.egress.origins[0].rules[1].id"},
		{"name of a GitRepository", "POST", "/api/v1/connections", conn("repo", ok), 422, validate.CodeNameTaken, "metadata.name"},
		{"no rules", "POST", "/api/v1/connections", conn("c-open", `{"name":"a","origin":"https://echo-a.test","rules":[]}`), 201, "", ""},
		{"rule without id", "POST", "/api/v1/connections", conn("c1", ok), 201, "", ""},
	})
	ref := core.ObjectRef{Kind: core.KindConnection, Name: "c1"}
	id := h.stored(ref).Spec.(*v1alpha1.ConnectionSpec).Egress.Origins[0].Rules[0].ID
	if !validate.ValidName(id) {
		t.Fatalf("assigned rule id %q", id)
	}
	runSaves(t, h, []saveCase{
		{"update with id echoed", "PUT", "/api/v1/connections/c1", conn("c1", `{"name":"a","origin":"https://echo-a.test","rules":[{"id":"`+id+`","path":"/other","methods":["GET"]}]}`), 200, "", ""},
	})
	if r := h.stored(ref).Spec.(*v1alpha1.ConnectionSpec).Egress.Origins[0].Rules[0]; r.ID != id || r.Path != "/other" {
		t.Errorf("rule after update %+v, want id %q", r, id)
	}
}

// TestEndpointUpdateDisable is IT-API-34: disable and re-enable keep the
// subscriptions; a type change needs a Credential of the matching type
// (DM-INV-34).
func TestEndpointUpdateDisable(t *testing.T) {
	h := newHarness(t)
	createAll(t, h)
	expect(t, h.write("POST", "/api/v1/credentials", `{"metadata":{"name":"hook-secret"},"spec":{"type":"webhook-shared-secret"},"value":{"data":"s3cret"}}`, "", asBob), 201, "")
	ep := func(spec string) string { return `{"metadata":{"name":"ep-bearer"},"spec":` + spec + `}` }
	runSaves(t, h, []saveCase{
		{"description", "PUT", "/api/v1/endpoints/ep-bearer", ep(`{"type":"bearer-token","credentialRef":{"name":"ep-token"},"internal":true,"description":"d"}`), 200, "", ""},
		{"disable", "PUT", "/api/v1/endpoints/ep-bearer", ep(`{"type":"bearer-token","credentialRef":{"name":"ep-token"},"internal":false,"external":false}`), 200, "", ""},
	})
	var we WorkerEndpoints
	h.do("GET", "/api/v1/workers/review/endpoints", nil, asBob).decode(t, &we)
	if u := we.RuntimeAgents[0].EndpointUrls; len(u) != 1 || u[0].Disabled == nil || !*u[0].Disabled {
		t.Errorf("disabled Endpoint in E37: %s", mustJSON(t, u))
	}
	runSaves(t, h, []saveCase{
		{"re-enable", "PATCH", "/api/v1/endpoints/ep-bearer", `{"spec":{"internal":true}}`, 200, "", ""},
		{"webhook with bearer credential", "PATCH", "/api/v1/endpoints/ep-bearer", `{"spec":{"type":"webhook"}}`, 422, errs.CodeCredentialTypeMismatch, ""},
		{"webhook with webhook credential", "PATCH", "/api/v1/endpoints/ep-bearer", `{"spec":{"type":"webhook","credentialRef":{"name":"hook-secret"}}}`, 200, "", ""},
		{"webhook config over http", "PATCH", "/api/v1/endpoints/ep-bearer", `{"spec":{"webhook":{"externalConfigUrl":"http://hooks.example.com"}}}`, 422, errs.CodeInvalidSpec, "spec.webhook.externalConfigUrl"},
		{"webhook config over https", "PATCH", "/api/v1/endpoints/ep-bearer", `{"spec":{"webhook":{"externalConfigUrl":"https://hooks.example.com"}}}`, 200, "", ""},
	})
	if refs := h.stored(core.ObjectRef{Kind: core.KindWorker, Name: "review"}).Spec.(*v1alpha1.WorkerSpec).EndpointRefs; len(refs) != 1 {
		t.Errorf("subscriptions after disable / enable: %v", refs)
	}
}

// TestWorkerEndpointRefs is IT-API-37: order kept, a disabled Endpoint may
// be subscribed, duplicates and missing Endpoints are 422 (DM-INV-38).
func TestWorkerEndpointRefs(t *testing.T) {
	h := newHarness(t)
	createAll(t, h)
	expect(t, h.write("POST", "/api/v1/endpoints", `{"metadata":{"name":"ep-off"},"spec":{"type":"open","internal":false,"external":false}}`, "", asBob), 201, "")
	w := func(refs string) string { return `{"metadata":{"name":"w2"},"spec":{"endpointRefs":[` + refs + `]}}` }
	runSaves(t, h, []saveCase{
		{"duplicate", "POST", "/api/v1/workers", w(`{"name":"ep-bearer"},{"name":"ep-bearer"}`), 422, errs.CodeInvalidSpec, "spec.endpointRefs[1].id"},
		{"missing", "POST", "/api/v1/workers", w(`{"name":"nope"}`), 422, "ReferenceNotFound", "spec.endpointRefs[0]"},
		{"disabled allowed", "POST", "/api/v1/workers", w(`{"name":"ep-off"},{"name":"ep-bearer"}`), 201, "", ""},
		{"order change", "PATCH", "/api/v1/workers/w2", `{"spec":{"endpointRefs":[{"name":"ep-bearer"},{"name":"ep-off"}]}}`, 200, "", ""},
	})
	var res genericResource
	h.do("GET", "/api/v1/workers/w2", nil, asBob).decode(t, &res)
	if got := mustJSON(t, res.Spec["endpointRefs"]); !strings.Contains(string(got), `"ep-bearer"},{"name":"ep-off"`) {
		t.Errorf("endpointRefs %s", got)
	}
}

// TestPromptLimit is IT-API-43: 65 536 bytes are accepted, 65 537 are 422
// PromptTooLarge, counted in bytes (multi-byte UTF-8 at the boundary), the
// same limit E2 reports.
func TestPromptLimit(t *testing.T) {
	h := newHarness(t)
	var c Config
	h.do("GET", "/api/v1/config", nil, asBob).decode(t, &c)
	at := strings.Repeat("a", c.Limits.PromptBytes-2) + "é" // 2 bytes
	over := strings.Repeat("a", c.Limits.PromptBytes-1) + "é"
	p := func(name, text string) string {
		return `{"metadata":{"name":"` + name + `"},"spec":{"text":"` + text + `"}}`
	}
	runSaves(t, h, []saveCase{
		{"65537 bytes", "POST", "/api/v1/prompts", p("p1", over), 422, errs.CodePromptTooLarge, "spec.text"},
		{"65536 bytes", "POST", "/api/v1/prompts", p("p1", at), 201, "", ""},
		{"update over", "PUT", "/api/v1/prompts/p1", p("p1", over), 422, errs.CodePromptTooLarge, "spec.text"},
	})
}

// TestCredentialSlots is IT-API-46: exactly one of credentialRef /
// secretRef in every slot (docs/00 §19.2, DM-INV-33).
func TestCredentialSlots(t *testing.T) {
	h := newHarness(t)
	createAll(t, h)
	const base = `,"baseUrl":"https://api.anthropic.com"`
	runSaves(t, h, []saveCase{
		{"model credentialRef", "POST", "/api/v1/models", modelBody("m1", base+`,"credentialRef":{"name":"anthropic-key"}`), 201, "", ""},
		{"model secretRef", "POST", "/api/v1/models", modelBody("m2", base+`,"secretRef":{"name":"k","key":"v"}`), 201, "", ""},
		{"model both", "POST", "/api/v1/models", modelBody("m3", base+`,"credentialRef":{"name":"anthropic-key"},"secretRef":{"name":"k","key":"v"}`), 422, errs.CodeCredentialSlotInvalid, "spec.secretRef"},
		{"model neither", "POST", "/api/v1/models", modelBody("m3", base), 422, errs.CodeCredentialSlotInvalid, "spec.credentialRef"},
		{"secretRef without key", "POST", "/api/v1/models", modelBody("m3", base+`,"secretRef":{"name":"k"}`), 422, errs.CodeInvalidSpec, "spec.secretRef.key"},
		{"connection both", "POST", "/api/v1/connections", `{"metadata":{"name":"c1"},"spec":{"egress":{"origins":[{"name":"a","origin":"https://a.test","rules":[],"credential":{"credentialRef":{"name":"ep-token"},"secretRef":{"name":"k","key":"v"},"in":"header","name":"Authorization","format":"Bearer {{value}}"}}]}}}`, 422, errs.CodeCredentialSlotInvalid, "spec.egress.origins[0].credential.secretRef"},
		{"connection query", "POST", "/api/v1/connections", `{"metadata":{"name":"c-query"},"spec":{"egress":{"origins":[{"name":"a","origin":"https://a.test","rules":[],"credential":{"credentialRef":{"name":"ep-token"},"in":"query","name":"api_key","format":"{{value}}"}}]}}}`, 201, "", ""},
		{"git both", "POST", "/api/v1/gitrepositories", `{"metadata":{"name":"g1"},"spec":{"url":"https://github.com/a/b","auth":{"scheme":"bearer","credentialRef":{"name":"ep-token"},"secretRef":{"name":"k","key":"v"}}}}`, 422, errs.CodeCredentialSlotInvalid, ""},
		{"bearer endpoint neither", "POST", "/api/v1/endpoints", `{"metadata":{"name":"e1"},"spec":{"type":"bearer-token"}}`, 422, errs.CodeCredentialRequired, ""},
		{"open endpoint with secretRef", "POST", "/api/v1/endpoints", `{"metadata":{"name":"e1"},"spec":{"type":"open","secretRef":{"name":"k","key":"v"}}}`, 422, errs.CodeCredentialForbidden, "spec.secretRef"},
		{"webhook endpoint secretRef", "POST", "/api/v1/endpoints", `{"metadata":{"name":"e2"},"spec":{"type":"webhook","secretRef":{"name":"k","key":"v"}}}`, 201, "", ""},
	})
}

// TestModelRules is IT-API-48 and IT-API-49: baseUrl required and https
// (A-30, docs/00 §20.4), a credential required, empty fields not stored.
func TestModelRules(t *testing.T) {
	h := newHarness(t)
	createAll(t, h)
	const cred = `,"credentialRef":{"name":"anthropic-key"}`
	runSaves(t, h, []saveCase{
		{"no baseUrl", "POST", "/api/v1/models", modelBody("m1", cred), 422, errs.CodeBaseURLRequired, "spec.baseUrl"},
		{"http baseUrl", "POST", "/api/v1/models", modelBody("m1", cred+`,"baseUrl":"http://api.example.com"`), 422, errs.CodeInvalidSpec, "spec.baseUrl"},
		{"no credential", "POST", "/api/v1/models", modelBody("m1", `,"baseUrl":"https://api.example.com"`), 422, errs.CodeCredentialSlotInvalid, "spec.credentialRef"},
		{"empty fields", "POST", "/api/v1/models", modelBody("m1", cred+`,"baseUrl":"https://api.example.com","fields":{"maxTokens":null}`), 201, "", ""},
		{"field set", "POST", "/api/v1/models", modelBody("m2", cred+`,"baseUrl":"https://api.example.com","fields":{"maxTokens":40}`), 201, "", ""},
	})
	if f := h.stored(core.ObjectRef{Kind: core.KindModel, Name: "m1"}).Spec.(*v1alpha1.ModelSpec).Fields; len(f) != 0 {
		t.Errorf("m1 fields stored: %v", f)
	}
	if f := h.stored(core.ObjectRef{Kind: core.KindModel, Name: "m2"}).Spec.(*v1alpha1.ModelSpec).Fields; len(f) != 1 || string(f["maxTokens"].Raw) != "40" {
		t.Errorf("m2 fields stored: %v", f)
	}
}

// TestGitRepositoryRules is IT-API-57: remote URL form and the auth scheme
// rules (DM-INV-19, DM-INV-45); names independent of the remote.
func TestGitRepositoryRules(t *testing.T) {
	h := newHarness(t)
	g := func(name, url, extra string) string {
		return `{"metadata":{"name":"` + name + `"},"spec":{"url":"` + url + `"` + extra + `}}`
	}
	const sref = `"secretRef":{"name":"k","key":"v"}`
	cases := []saveCase{
		{"valid", "POST", "/api/v1/gitrepositories", g("widgets-a", "https://github.com/acme/widgets", ""), 201, "", ""},
		{"valid .git", "POST", "/api/v1/gitrepositories", g("widgets-b", "https://github.com/other/widgets.git", ""), 201, "", ""},
	}
	for _, u := range []string{"http://github.com/acme/widgets", "https://github.com", "https://u:p@github.com/a/b", "https://github.com/a/b?x=1", "https://github.com/a/b#f", "https://github.com/a/b/"} {
		cases = append(cases, saveCase{"url " + u, "POST", "/api/v1/gitrepositories", g("g1", u, ""), 422, errs.CodeInvalidSpec, "spec.url"})
	}
	const ok = "https://github.com/a/b"
	cases = append(cases,
		saveCase{"egress", "POST", "/api/v1/gitrepositories", g("g1", ok, `,"egress":{}`), 422, errs.CodeInvalidSpec, ""},
		saveCase{"cloneInstructions", "POST", "/api/v1/gitrepositories", g("g1", ok, `,"cloneInstructions":{}`), 422, errs.CodeInvalidSpec, ""},
		saveCase{"basic without username", "POST", "/api/v1/gitrepositories", g("g1", ok, `,"auth":{"scheme":"basic",`+sref+`}`), 422, errs.CodeInvalidSpec, "spec.auth.username"},
		saveCase{"username with colon", "POST", "/api/v1/gitrepositories", g("g1", ok, `,"auth":{"scheme":"basic","username":"a:b",`+sref+`}`), 422, errs.CodeInvalidSpec, "spec.auth.username"},
		saveCase{"header without headerName", "POST", "/api/v1/gitrepositories", g("g1", ok, `,"auth":{"scheme":"header",`+sref+`}`), 422, errs.CodeInvalidSpec, "spec.auth.headerName"},
		saveCase{"bearer with username", "POST", "/api/v1/gitrepositories", g("g1", ok, `,"auth":{"scheme":"bearer","username":"a",`+sref+`}`), 422, errs.CodeInvalidSpec, "spec.auth.username"},
		saveCase{"format on basic", "POST", "/api/v1/gitrepositories", g("g1", ok, `,"auth":{"scheme":"basic","username":"a","format":"x {{value}}",`+sref+`}`), 422, errs.CodeInvalidSpec, "spec.auth.format"},
		saveCase{"basic with username", "POST", "/api/v1/gitrepositories", g("g1", ok, `,"auth":{"scheme":"basic","username":"a",`+sref+`}`), 201, "", ""},
	)
	runSaves(t, h, cases)
}
