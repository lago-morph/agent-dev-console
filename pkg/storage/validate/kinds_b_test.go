package validate_test

import (
	"strings"
	"testing"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
)

const id2 = "0b0c1d2e-0000-4000-8000-000000000002"

func conn(mut func(*v1alpha1.ConnectionSpec)) *v1alpha1.ConnectionSpec {
	c := &v1alpha1.ConnectionSpec{
		Egress: v1alpha1.EgressSpec{Origins: []v1alpha1.EgressOrigin{
			{Name: "api", Origin: "https://api.github.com", Rules: []v1alpha1.EgressRule{
				{ID: "r1", Path: "/repos", Methods: []v1alpha1.HTTPMethod{"GET", "POST"}},
				{ID: "r2", Path: "/", Methods: []v1alpha1.HTTPMethod{"HEAD"}},
			}, Credential: &v1alpha1.CredentialBinding{CredentialRef: ref(), In: "header", Name: "Authorization", Format: "Bearer {{value}}"}},
			{Name: "uploads", Origin: "https://uploads.github.com:8443"},
		}},
	}
	if mut != nil {
		mut(c)
	}
	return c
}

func rule(c *v1alpha1.ConnectionSpec) *v1alpha1.EgressRule { return &c.Egress.Origins[0].Rules[0] }

func TestValidateConnection(t *testing.T) {
	const r0 = "spec.egress.origins[0].rules[0]"
	run(t, core.KindConnection, []tcase{
		{name: "valid", spec: conn(nil)},
		{name: "no credential", spec: conn(func(c *v1alpha1.ConnectionSpec) { c.Egress.Origins[0].Credential = nil })},
		{name: "query, plain format", spec: conn(func(c *v1alpha1.ConnectionSpec) {
			ocred(c, 0).In, ocred(c, 0).Name, ocred(c, 0).Format = "query", "api_key", "{{value}}"
		})},
		{name: "header, plain format", spec: conn(func(c *v1alpha1.ConnectionSpec) { ocred(c, 0).Format = "{{value}}" })},
		{name: "query, prefixed format", spec: conn(func(c *v1alpha1.ConnectionSpec) {
			ocred(c, 0).In, ocred(c, 0).Name = "query", "api_key"
		}), path: "spec.egress.origins[0].credential.format", code: errs.CodeInvalidSpec},
		{name: "query, format without value", spec: conn(func(c *v1alpha1.ConnectionSpec) {
			ocred(c, 0).In, ocred(c, 0).Format = "query", "x"
		}), path: "spec.egress.origins[0].credential.format", code: errs.CodeInvalidSpec},
		{name: "no origins", spec: conn(func(c *v1alpha1.ConnectionSpec) { c.Egress.Origins = nil }), path: "spec.egress.origins", code: errs.CodeInvalidSpec},
		{name: "origin name twice", spec: conn(func(c *v1alpha1.ConnectionSpec) { c.Egress.Origins[1].Name = "api" }), path: "spec.egress.origins[1].name", code: errs.CodeInvalidSpec},
		{name: "origin name invalid", spec: conn(func(c *v1alpha1.ConnectionSpec) { c.Egress.Origins[1].Name = "Up" }), path: "spec.egress.origins[1].name", code: errs.CodeInvalidSpec},
		{name: "origin url twice", spec: conn(func(c *v1alpha1.ConnectionSpec) { c.Egress.Origins[1].Origin = "https://api.github.com" }), path: "spec.egress.origins[1].origin", code: errs.CodeInvalidSpec},
		{name: "origin http", spec: conn(func(c *v1alpha1.ConnectionSpec) { c.Egress.Origins[0].Origin = "http://api.github.com" }), path: "spec.egress.origins[0].origin", code: errs.CodeInvalidSpec},
		{name: "origin with path", spec: conn(func(c *v1alpha1.ConnectionSpec) { c.Egress.Origins[0].Origin = "https://api.github.com/v3" }), path: "spec.egress.origins[0].origin", code: errs.CodeInvalidSpec},
		{name: "origin with userinfo", spec: conn(func(c *v1alpha1.ConnectionSpec) { c.Egress.Origins[0].Origin = "https://u:p@api.github.com" }), path: "spec.egress.origins[0].origin", code: errs.CodeInvalidSpec},
		{name: "origin wildcard", spec: conn(func(c *v1alpha1.ConnectionSpec) { c.Egress.Origins[0].Origin = "https://*.github.com" }), path: "spec.egress.origins[0].origin", code: errs.CodeInvalidSpec},
		{name: "rule without id", spec: conn(func(c *v1alpha1.ConnectionSpec) { rule(c).ID = "" }), path: r0 + ".id", code: errs.CodeInvalidSpec},
		{name: "rule id twice", spec: conn(func(c *v1alpha1.ConnectionSpec) { rule(c).ID = "r2" }), path: "spec.egress.origins[0].rules[1].id", code: errs.CodeInvalidSpec},
		{name: "path without /", spec: conn(func(c *v1alpha1.ConnectionSpec) { rule(c).Path = "repos" }), path: r0 + ".path", code: errs.CodeInvalidSpec},
		{name: "path ending /", spec: conn(func(c *v1alpha1.ConnectionSpec) { rule(c).Path = "/repos/" }), path: r0 + ".path", code: errs.CodeInvalidSpec},
		{name: "path glob", spec: conn(func(c *v1alpha1.ConnectionSpec) { rule(c).Path = "/repos/*?x" }), path: r0 + ".path", code: errs.CodeInvalidSpec},
		{name: "no methods", spec: conn(func(c *v1alpha1.ConnectionSpec) { rule(c).Methods = nil }), path: r0 + ".methods", code: errs.CodeInvalidSpec},
		{name: "method twice", spec: conn(func(c *v1alpha1.ConnectionSpec) { rule(c).Methods = []v1alpha1.HTTPMethod{"GET", "GET"} }), path: r0 + ".methods[1]", code: errs.CodeInvalidSpec},
		{name: "unknown method", spec: conn(func(c *v1alpha1.ConnectionSpec) { rule(c).Methods = []v1alpha1.HTTPMethod{"get"} }), path: r0 + ".methods[0]", code: errs.CodeInvalidSpec},
		{name: "binding both", spec: conn(func(c *v1alpha1.ConnectionSpec) { ocred(c, 0).SecretRef = sref() }), path: "spec.egress.origins[0].credential.secretRef", code: errs.CodeCredentialSlotInvalid},
		{name: "binding neither", spec: conn(func(c *v1alpha1.ConnectionSpec) { ocred(c, 0).CredentialRef = nil }), path: "spec.egress.origins[0].credential.credentialRef", code: errs.CodeCredentialSlotInvalid},
		{name: "binding in", spec: conn(func(c *v1alpha1.ConnectionSpec) { ocred(c, 0).In = "body" }), path: "spec.egress.origins[0].credential.in", code: errs.CodeInvalidSpec},
		{name: "binding name", spec: conn(func(c *v1alpha1.ConnectionSpec) { ocred(c, 0).Name = "X Key" }), path: "spec.egress.origins[0].credential.name", code: errs.CodeInvalidSpec},
		{name: "format without value", spec: conn(func(c *v1alpha1.ConnectionSpec) { ocred(c, 0).Format = "Bearer" }), path: "spec.egress.origins[0].credential.format", code: errs.CodeInvalidSpec},
		{name: "format text after value", spec: conn(func(c *v1alpha1.ConnectionSpec) { ocred(c, 0).Format = "{{value}}x" }), path: "spec.egress.origins[0].credential.format", code: errs.CodeInvalidSpec},
		{name: "format two values", spec: conn(func(c *v1alpha1.ConnectionSpec) { ocred(c, 0).Format = "{{value}}{{value}}" }), path: "spec.egress.origins[0].credential.format", code: errs.CodeInvalidSpec},
	})
}

// originConn is conn with a credential on both origins: api with a
// credentialRef, uploads with a secretRef in the query (docs/00 §31).
func originConn(mut func(*v1alpha1.ConnectionSpec)) *v1alpha1.ConnectionSpec {
	return conn(func(c *v1alpha1.ConnectionSpec) {
		c.Egress.Origins[0].Credential = &v1alpha1.CredentialBinding{CredentialRef: ref(), In: "header", Name: "Authorization", Format: "Bearer {{value}}"}
		c.Egress.Origins[1].Credential = &v1alpha1.CredentialBinding{SecretRef: sref(), In: "query", Name: "api_key", Format: "{{value}}"}
		if mut != nil {
			mut(c)
		}
	})
}

func ocred(c *v1alpha1.ConnectionSpec, i int) *v1alpha1.CredentialBinding {
	return c.Egress.Origins[i].Credential
}

// TestConnectionOriginCredential: the CredentialBinding rules per origin
// (DM-INV-17 extended per docs/00 §31) at spec.egress.origins[i].credential.*.
func TestConnectionOriginCredential(t *testing.T) {
	const o0, o1 = "spec.egress.origins[0].credential.", "spec.egress.origins[1].credential."
	run(t, core.KindConnection, []tcase{
		{name: "two origins, two credentials", spec: originConn(nil)},
		{name: "one origin without credential", spec: originConn(func(c *v1alpha1.ConnectionSpec) { c.Egress.Origins[1].Credential = nil })},
		{name: "same Credential on two origins", spec: originConn(func(c *v1alpha1.ConnectionSpec) {
			ocred(c, 1).SecretRef, ocred(c, 1).CredentialRef = nil, ref()
		})},
		{name: "both slots", spec: originConn(func(c *v1alpha1.ConnectionSpec) { ocred(c, 0).SecretRef = sref() }), path: o0 + "secretRef", code: errs.CodeCredentialSlotInvalid},
		{name: "neither slot", spec: originConn(func(c *v1alpha1.ConnectionSpec) { ocred(c, 1).SecretRef = nil }), path: o1 + "credentialRef", code: errs.CodeCredentialSlotInvalid},
		{name: "bad credentialRef id", spec: originConn(func(c *v1alpha1.ConnectionSpec) { ocred(c, 0).CredentialRef.ID = "x" }), path: o0 + "credentialRef.id", code: errs.CodeInvalidSpec},
		{name: "bad secretRef name", spec: originConn(func(c *v1alpha1.ConnectionSpec) { ocred(c, 1).SecretRef.Name = "Bad_Name" }), path: o1 + "secretRef.name", code: errs.CodeInvalidSpec},
		{name: "in", spec: originConn(func(c *v1alpha1.ConnectionSpec) { ocred(c, 0).In = "body" }), path: o0 + "in", code: errs.CodeInvalidSpec},
		{name: "name", spec: originConn(func(c *v1alpha1.ConnectionSpec) { ocred(c, 0).Name = "X Key" }), path: o0 + "name", code: errs.CodeInvalidSpec},
		{name: "format without value", spec: originConn(func(c *v1alpha1.ConnectionSpec) { ocred(c, 0).Format = "Bearer" }), path: o0 + "format", code: errs.CodeInvalidSpec},
		{name: "format text after value", spec: originConn(func(c *v1alpha1.ConnectionSpec) { ocred(c, 0).Format = "{{value}}x" }), path: o0 + "format", code: errs.CodeInvalidSpec},
		{name: "query, prefixed format", spec: originConn(func(c *v1alpha1.ConnectionSpec) { ocred(c, 1).Format = "Bearer {{value}}" }), path: o1 + "format", code: errs.CodeInvalidSpec},
	})
}

func repo(url string, auth *v1alpha1.GitAuth) *v1alpha1.GitRepositorySpec {
	return &v1alpha1.GitRepositorySpec{URL: url, Auth: auth}
}

func TestValidateGitRepository(t *testing.T) {
	const u = "https://github.com/example/widgets.git"
	basic := func(mut func(*v1alpha1.GitAuth)) *v1alpha1.GitAuth {
		a := &v1alpha1.GitAuth{CredentialRef: ref(), Scheme: "basic", Username: "x-access-token"}
		if mut != nil {
			mut(a)
		}
		return a
	}
	run(t, core.KindGitRepository, []tcase{
		{name: "public", spec: repo("https://github.com/example/widgets", nil)},
		{name: "basic", spec: repo(u, basic(nil))},
		{name: "bearer", spec: repo(u, &v1alpha1.GitAuth{SecretRef: sref(), Scheme: "bearer"})},
		{name: "header", spec: repo("https://git.example.com:8443/a/b/c", &v1alpha1.GitAuth{CredentialRef: ref(), Scheme: "header", HeaderName: "X-Token", Format: "token {{value}}"})},
		{name: "http", spec: repo("http://github.com/a/b", nil), path: "spec.url", code: errs.CodeInvalidSpec},
		{name: "no path", spec: repo("https://github.com", nil), path: "spec.url", code: errs.CodeInvalidSpec},
		{name: "trailing slash", spec: repo("https://github.com/a/b/", nil), path: "spec.url", code: errs.CodeInvalidSpec},
		{name: "userinfo", spec: repo("https://u@github.com/a/b", nil), path: "spec.url", code: errs.CodeInvalidSpec},
		{name: "query", spec: repo("https://github.com/a/b?x=1", nil), path: "spec.url", code: errs.CodeInvalidSpec},
		{name: "fragment", spec: repo("https://github.com/a/b#x", nil), path: "spec.url", code: errs.CodeInvalidSpec},
		{name: "no url", spec: repo("", nil), path: "spec.url", code: errs.CodeInvalidSpec},
		{name: "auth neither", spec: repo(u, basic(func(a *v1alpha1.GitAuth) { a.CredentialRef = nil })), path: "spec.auth.credentialRef", code: errs.CodeCredentialSlotInvalid},
		{name: "auth both", spec: repo(u, basic(func(a *v1alpha1.GitAuth) { a.SecretRef = sref() })), path: "spec.auth.secretRef", code: errs.CodeCredentialSlotInvalid},
		{name: "scheme", spec: repo(u, basic(func(a *v1alpha1.GitAuth) { a.Scheme = "digest" })), path: "spec.auth.scheme", code: errs.CodeInvalidSpec},
		{name: "basic without username", spec: repo(u, basic(func(a *v1alpha1.GitAuth) { a.Username = "" })), path: "spec.auth.username", code: errs.CodeInvalidSpec},
		{name: "username with colon", spec: repo(u, basic(func(a *v1alpha1.GitAuth) { a.Username = "a:b" })), path: "spec.auth.username", code: errs.CodeInvalidSpec},
		{name: "username on bearer", spec: repo(u, basic(func(a *v1alpha1.GitAuth) { a.Scheme = "bearer" })), path: "spec.auth.username", code: errs.CodeInvalidSpec},
		{name: "header without headerName", spec: repo(u, &v1alpha1.GitAuth{CredentialRef: ref(), Scheme: "header"}), path: "spec.auth.headerName", code: errs.CodeInvalidSpec},
		{name: "headerName on basic", spec: repo(u, basic(func(a *v1alpha1.GitAuth) { a.HeaderName = "X" })), path: "spec.auth.headerName", code: errs.CodeInvalidSpec},
		{name: "format on basic", spec: repo(u, basic(func(a *v1alpha1.GitAuth) { a.Format = "{{value}}" })), path: "spec.auth.format", code: errs.CodeInvalidSpec},
		{name: "bad format", spec: repo(u, &v1alpha1.GitAuth{CredentialRef: ref(), Scheme: "header", HeaderName: "X", Format: "x"}), path: "spec.auth.format", code: errs.CodeInvalidSpec},
	})
}

func TestValidateWorker(t *testing.T) {
	text, empty := "hi", ""
	pr := &v1alpha1.LocalObjectRef{ID: credID}
	wr := func(ids ...string) []v1alpha1.WorkerRef {
		var out []v1alpha1.WorkerRef
		for _, id := range ids {
			out = append(out, v1alpha1.WorkerRef{LocalObjectRef: v1alpha1.LocalObjectRef{ID: id}})
		}
		return out
	}
	run(t, core.KindWorker, []tcase{
		{name: "empty", spec: &v1alpha1.WorkerSpec{}},
		{name: "valid", spec: &v1alpha1.WorkerSpec{
			SystemPrompt: []v1alpha1.PromptChainItem{{PromptRef: pr}, {Text: &text}, {PromptRef: pr}},
			ModelRefs:    wr(credID, id2), ConnectionRefs: wr(credID), GitRepositoryRefs: wr(credID), EndpointRefs: wr(credID, id2),
		}},
		{name: "chain item both", spec: &v1alpha1.WorkerSpec{SystemPrompt: []v1alpha1.PromptChainItem{{PromptRef: pr, Text: &text}}}, path: "spec.systemPrompt[0]", code: errs.CodeInvalidSpec},
		{name: "chain item neither", spec: &v1alpha1.WorkerSpec{SystemPrompt: []v1alpha1.PromptChainItem{{Text: &text}, {}}}, path: "spec.systemPrompt[1]", code: errs.CodeInvalidSpec},
		{name: "empty text", spec: &v1alpha1.WorkerSpec{SystemPrompt: []v1alpha1.PromptChainItem{{Text: &empty}}}, path: "spec.systemPrompt[0].text", code: errs.CodeInvalidSpec},
		{name: "bad prompt id", spec: &v1alpha1.WorkerSpec{SystemPrompt: []v1alpha1.PromptChainItem{{PromptRef: &v1alpha1.LocalObjectRef{ID: "base"}}}}, path: "spec.systemPrompt[0].promptRef.id", code: errs.CodeInvalidSpec},
		{name: "model twice", spec: &v1alpha1.WorkerSpec{ModelRefs: wr(credID, credID)}, path: "spec.modelRefs[1].id", code: errs.CodeInvalidSpec},
		{name: "connection twice", spec: &v1alpha1.WorkerSpec{ConnectionRefs: wr(id2, id2)}, path: "spec.connectionRefs[1].id", code: errs.CodeInvalidSpec},
		{name: "repo twice", spec: &v1alpha1.WorkerSpec{GitRepositoryRefs: wr(id2, id2)}, path: "spec.gitRepositoryRefs[1].id", code: errs.CodeInvalidSpec},
		{name: "endpoint twice (DM-INV-38)", spec: &v1alpha1.WorkerSpec{EndpointRefs: wr(id2, credID, id2)}, path: "spec.endpointRefs[2].id", code: errs.CodeInvalidSpec},
		{name: "bad model id", spec: &v1alpha1.WorkerSpec{ModelRefs: wr("alpha")}, path: "spec.modelRefs[0].id", code: errs.CodeInvalidSpec},
		// adc-eye.1: filterTo only on gitRepositoryRefs, as a clean repository path.
		{name: "filterTo", spec: &v1alpha1.WorkerSpec{GitRepositoryRefs: filtered(id2, "services/billing")}},
		{name: "filterTo one segment", spec: &v1alpha1.WorkerSpec{GitRepositoryRefs: filtered(id2, "docs")}},
		{name: "filterTo on a connection", spec: &v1alpha1.WorkerSpec{ConnectionRefs: filtered(id2, "src")}, path: "spec.connectionRefs[0].filterTo", code: errs.CodeInvalidSpec},
		{name: "filterTo on an endpoint", spec: &v1alpha1.WorkerSpec{EndpointRefs: filtered(id2, "src")}, path: "spec.endpointRefs[0].filterTo", code: errs.CodeInvalidSpec},
		{name: "filterTo leading slash", spec: &v1alpha1.WorkerSpec{GitRepositoryRefs: filtered(id2, "/src")}, path: "spec.gitRepositoryRefs[0].filterTo", code: errs.CodeInvalidSpec},
		{name: "filterTo trailing slash", spec: &v1alpha1.WorkerSpec{GitRepositoryRefs: filtered(id2, "src/")}, path: "spec.gitRepositoryRefs[0].filterTo", code: errs.CodeInvalidSpec},
		{name: "filterTo empty segment", spec: &v1alpha1.WorkerSpec{GitRepositoryRefs: filtered(id2, "a//b")}, path: "spec.gitRepositoryRefs[0].filterTo", code: errs.CodeInvalidSpec},
		{name: "filterTo dot-dot", spec: &v1alpha1.WorkerSpec{GitRepositoryRefs: filtered(id2, "a/../b")}, path: "spec.gitRepositoryRefs[0].filterTo", code: errs.CodeInvalidSpec},
		{name: "filterTo dot", spec: &v1alpha1.WorkerSpec{GitRepositoryRefs: filtered(id2, ".")}, path: "spec.gitRepositoryRefs[0].filterTo", code: errs.CodeInvalidSpec},
		{name: "filterTo control char", spec: &v1alpha1.WorkerSpec{GitRepositoryRefs: filtered(id2, "a\nb")}, path: "spec.gitRepositoryRefs[0].filterTo", code: errs.CodeInvalidSpec},
		{name: "filterTo too long", spec: &v1alpha1.WorkerSpec{GitRepositoryRefs: filtered(id2, strings.Repeat("a", 1025))}, path: "spec.gitRepositoryRefs[0].filterTo", code: errs.CodeInvalidSpec},
	})
}

func filtered(id, path string) []v1alpha1.WorkerRef {
	return []v1alpha1.WorkerRef{{LocalObjectRef: v1alpha1.LocalObjectRef{ID: id}, FilterTo: path}}
}
