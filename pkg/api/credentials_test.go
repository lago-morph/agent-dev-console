package api

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
	"github.com/lago-morph/agent-dev-console/pkg/credentials"
	"github.com/lago-morph/agent-dev-console/pkg/objectstore"
)

// failingStore is the fake ObjectStore whose Mutate fails while fail is
// set, as when git rejects the push.
type failingStore struct {
	objectstore.ObjectStore
	fail error
}

func (s *failingStore) Mutate(ctx context.Context, m objectstore.Mutation) (objectstore.CommitResult, error) {
	if s.fail != nil {
		return objectstore.CommitResult{}, s.fail
	}
	return s.ObjectStore.Mutate(ctx, m)
}

// recordingCreds records the Puts and Deletes of a CredentialStore.
type recordingCreds struct {
	credentials.CredentialStore
	puts, deletes []string // credential names
}

func (c *recordingCreds) Put(ctx context.Context, ref credentials.CredentialRef, v credentials.Value) error {
	c.puts = append(c.puts, ref.Name)
	return c.CredentialStore.Put(ctx, ref, v)
}

func (c *recordingCreds) Delete(ctx context.Context, ref credentials.CredentialRef) error {
	c.deletes = append(c.deletes, ref.Name)
	return c.CredentialStore.Delete(ctx, ref)
}

func (h *harness) value(name string) (string, error) {
	h.t.Helper()
	rec := h.stored(core.ObjectRef{Kind: core.KindCredential, Name: name})
	cref, _ := credentialRef(rec)
	v, err := h.creds.Display(context.Background(), cref)
	return string(v["value"]), err
}

// TestCreateWithValueCompensation is IT-API-13.
func TestCreateWithValueCompensation(t *testing.T) {
	fs, rc := &failingStore{}, &recordingCreds{}
	h := newHarness(t, func(d *Deps) {
		fs.ObjectStore, d.Store = d.Store, fs
		rc.CredentialStore, d.Credentials = d.Credentials, rc
	})
	createAll(t, h)
	// (a) Put before the commit; the manifest has valueVersion 1.
	if v, err := h.value("anthropic-key"); err != nil || v != "sk-test-1" {
		t.Errorf("value %q, %v", v, err)
	}
	if vv := h.stored(core.ObjectRef{Kind: core.KindCredential, Name: "anthropic-key"}).Spec.(*v1alpha1.CredentialSpec).ValueVersion; vv != 1 {
		t.Errorf("valueVersion %d", vv)
	}
	// (b) the commit fails: 503 gitUnavailable, the value is deleted again.
	fs.fail = &errs.UnavailableError{Dependency: errs.DependencyGit}
	p := expect(t, h.write("POST", "/api/v1/credentials", `{"metadata":{"name":"c2"},"spec":{"type":"generic"},"value":{"data":"v"}}`, "", asBob), 503, codeGitUnavailable)
	if p.ValueStored != nil && *p.ValueStored {
		t.Error("valueStored after compensation")
	}
	if strings.Join(rc.puts, ",") != "anthropic-key,ep-token,c2" || strings.Join(rc.deletes, ",") != "c2" {
		t.Errorf("puts %v deletes %v", rc.puts, rc.deletes)
	}
	fs.fail = nil
	// A missing or empty value, or an invalid request, stores nothing.
	for _, body := range []string{
		`{"metadata":{"name":"c3"},"spec":{"type":"generic"}}`,
		`{"metadata":{"name":"c3"},"spec":{"type":"generic"},"value":{"data":""}}`,
		`{"metadata":{"name":"c3"},"spec":{"type":"generic","nope":1},"value":{"data":"v"}}`,
		`{"metadata":{"name":"anthropic-key"},"spec":{"type":"generic"},"value":{"data":"v"}}`,
	} {
		if r := h.write("POST", "/api/v1/credentials", body, "", asBob); r.StatusCode != 422 && r.StatusCode != 409 {
			t.Errorf("%s: %d", body, r.StatusCode)
		}
	}
	if len(rc.puts) != 3 {
		t.Errorf("puts after invalid creates: %v", rc.puts)
	}
}

// TestSetAndDisplayValue is IT-API-52 and the metadata read E12.
func TestSetAndDisplayValue(t *testing.T) {
	h := newHarness(t)
	createAll(t, h)
	var meta CredentialValueMeta
	h.do("GET", "/api/v1/credentials/ep-token/value", nil, asAlice).decode(t, &meta)
	if meta.ValueVersion != 1 || meta.UpdatedBy == nil || *meta.UpdatedBy != "bob" {
		t.Errorf("meta %+v", meta)
	}
	r := h.write("PUT", "/api/v1/credentials/ep-token/value", `{"data":"tok-2"}`, "", asAlice)
	expect(t, r, 200, "")
	r.decode(t, &meta)
	if meta.ValueVersion != 2 || *meta.UpdatedBy != "alice" || r.Header.Get("X-ADC-Commit") != h.headCommit() {
		t.Errorf("after set: %+v", meta)
	}
	r = h.do("POST", "/api/v1/credentials/ep-token/value:display", nil, asAlice)
	var v CredentialValue
	r.decode(t, &v)
	if r.StatusCode != 200 || v.Value != "tok-2" || r.Header.Get("Cache-Control") != "no-store" {
		t.Errorf("display: %d %+v %q", r.StatusCode, v, r.Header.Get("Cache-Control"))
	}
	expect(t, h.write("PUT", "/api/v1/credentials/ep-token/value", `{"data":""}`, "", asAlice), 422, codeValidation)
	expect(t, h.write("PUT", "/api/v1/credentials/ep-token/value", `{"data":"x","extra":1}`, "", asAlice), 422, codeValidation)
	expect(t, h.write("PUT", "/api/v1/credentials/nope/value", `{"data":"x"}`, "", asAlice), 404, codeNotFound)
	expect(t, h.do("POST", "/api/v1/credentials/nope/value:display", nil, asAlice), 404, codeNotFound)
	expect(t, h.do("GET", "/api/v1/credentials/nope/value", nil, asAlice), 404, codeNotFound)
	expect(t, h.write("PUT", "/api/v1/credentials/ep-token/value", `{"data":"x"}`, "0000000000000000000000000000000000000000", asAlice), 422, codeValidation)
}

// TestDisplayHygiene is IT-API-10: the value appears only in the E16
// response.
func TestDisplayHygiene(t *testing.T) {
	h := newHarness(t)
	createAll(t, h)
	const canary = "CANARY-api-0123456789abcdef0123456789abcdef"
	expect(t, h.write("PUT", "/api/v1/credentials/anthropic-key/value", `{"data":"`+canary+`"}`, "", asBob), 200, "")
	for _, p := range []string{
		"/api/v1/credentials", "/api/v1/credentials/anthropic-key", "/api/v1/credentials/anthropic-key/value",
		"/api/v1/credentials/anthropic-key/referrers", "/api/v1/models/alpha",
	} {
		if r := h.do("GET", p, nil, asBob); strings.Contains(string(r.body), canary) {
			t.Errorf("GET %s shows the value", p)
		}
	}
	if r := h.do("POST", "/api/v1/credentials/anthropic-key/value:display", nil, asBob); !strings.Contains(string(r.body), canary) {
		t.Errorf("display: %s", r.body)
	}
}

// TestDeleteDeletesValue is IT-API-51.
func TestDeleteDeletesValue(t *testing.T) {
	h := newHarness(t)
	expect(t, h.write("POST", "/api/v1/credentials", `{"metadata":{"name":"c1"},"spec":{"type":"generic"},"value":{"data":"v"}}`, "", asBob), 201, "")
	rec := h.stored(core.ObjectRef{Kind: core.KindCredential, Name: "c1"})
	cref, _ := credentialRef(rec)
	expect(t, h.write("DELETE", "/api/v1/credentials/c1", nil, "", asBob), 200, "")
	var nf *errs.NotFoundError
	if _, err := h.creds.Display(context.Background(), cref); !errors.As(err, &nf) {
		t.Errorf("value still there: %v", err)
	}
}

// TestValueEndpointsPermissions is IT-PM-09 with a role-aware stub until
// the real PolicyEngine (C3) is wired (adc-b1y.10): set and display are
// allowed exactly when the principal may set the value.
func TestValueEndpointsPermissions(t *testing.T) {
	h := newHarness(t, func(d *Deps) { d.Policy = adminEditPolicy{} })
	createAll(t, h) // anthropic-key: adminEdit (kind default); ep-token: adminEdit cleared below
	expect(t, h.write("PUT", "/api/v1/credentials/ep-token/flags", `{"adminEdit":false,"adminConnect":false}`, "", asBob), 200, "")
	for _, c := range []struct {
		cred    string
		who     map[string]string
		allowed bool
	}{
		{"anthropic-key", asAlice, false}, {"anthropic-key", asBob, true},
		{"ep-token", asAlice, true}, {"ep-token", asBob, true},
	} {
		set := h.write("PUT", "/api/v1/credentials/"+c.cred+"/value", `{"data":"x"}`, "", c.who)
		show := h.do("POST", "/api/v1/credentials/"+c.cred+"/value:display", nil, c.who)
		meta := h.do("GET", "/api/v1/credentials/"+c.cred+"/value", nil, c.who)
		if c.allowed {
			expect(t, set, 200, "")
			expect(t, show, 200, "")
		} else {
			if p := expect(t, set, 403, codeForbidden); p.Violations == nil || len(*p.Violations) == 0 {
				t.Errorf("no violations: %s", set.body)
			}
			expect(t, show, 403, codeForbidden)
		}
		expect(t, meta, 200, "")
	}
}

// TestValueStoredOnCommitFailure: a value write whose commit fails says that
// the value is stored (R0 R-b).
func TestValueStoredOnCommitFailure(t *testing.T) {
	fs := &failingStore{}
	h := newHarness(t, func(d *Deps) { fs.ObjectStore = d.Store; d.Store = fs })
	createAll(t, h)
	fs.fail = &errs.UnavailableError{Dependency: errs.DependencyGit}
	p := expect(t, h.write("PUT", "/api/v1/credentials/ep-token/value", `{"data":"tok-9"}`, "", asBob), 503, codeGitUnavailable)
	if p.ValueStored == nil || !*p.ValueStored {
		t.Errorf("valueStored missing: %+v", p)
	}
	if v, _ := h.value("ep-token"); v != "tok-9" {
		t.Errorf("value %q", v)
	}
}
