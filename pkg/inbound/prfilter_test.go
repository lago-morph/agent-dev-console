package inbound

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lago-morph/agent-dev-console/pkg/contracttest/fakea2a"
)

// Tests of the pull-request path filter (bead adc-eye.1). The provider APIs
// are stubs built from the GitHub and Bitbucket Cloud documentation; the
// Bitbucket Cloud parts are NOT tested against a live Bitbucket endpoint.

var gitToken = SecretKey{Secret: "adc-cred-git-token", Key: "value"}

const gitTokenValue = "CANARY-git-token"

// providerStub serves GitHub GET /repos/{o}/{r}/pulls/{n}/files and
// Bitbucket Cloud GET /repositories/{w}/{s}/pullrequests/{id}/diffstat
// (302 to the repository diffstat, as Bitbucket does) from fixed file lists.
type providerStub struct {
	srv   *httptest.Server
	files map[string][]string // "owner/repo#n" → changed paths
	mu    sync.Mutex
	auth  []string // Authorization of every request
	fail  bool
}

func newProviderStub(t *testing.T) *providerStub {
	p := &providerStub{files: map[string][]string{}}
	p.srv = httptest.NewServer(http.HandlerFunc(p.serve))
	t.Cleanup(p.srv.Close)
	return p
}

func (p *providerStub) serve(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	p.auth = append(p.auth, r.Header.Get("Authorization"))
	fail := p.fail
	p.mu.Unlock()
	if fail {
		http.Error(w, "nope", http.StatusUnauthorized)
		return
	}
	seg := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	switch {
	// GitHub: /gh/repos/{o}/{r}/pulls/{n}/files
	case len(seg) == 7 && seg[0] == "gh" && seg[1] == "repos" && seg[4] == "pulls" && seg[6] == "files":
		files := p.files[seg[2]+"/"+seg[3]+"#"+seg[5]]
		per, _ := strconv.Atoi(r.URL.Query().Get("per_page"))
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		if per <= 0 || page <= 0 {
			http.Error(w, "paging", http.StatusBadRequest)
			return
		}
		lo, hi := min((page-1)*per, len(files)), min(page*per, len(files))
		out := []map[string]string{}
		for _, f := range files[lo:hi] {
			out = append(out, map[string]string{"filename": f, "status": "modified"})
		}
		_ = json.NewEncoder(w).Encode(out)
	// Bitbucket Cloud: /bb/repositories/{w}/{s}/pullrequests/{id}/diffstat → 302
	case len(seg) == 7 && seg[0] == "bb" && seg[1] == "repositories" && seg[4] == "pullrequests" && seg[6] == "diffstat":
		http.Redirect(w, r, fmt.Sprintf("/bb/repositories/%s/%s/diffstat/%s..base?topic=true", seg[2], seg[3], seg[5]), http.StatusFound)
	// Bitbucket Cloud: /bb/repositories/{w}/{s}/diffstat/{spec}, 2 per page
	case len(seg) == 6 && seg[0] == "bb" && seg[4] == "diffstat":
		id, _, _ := strings.Cut(seg[5], "..")
		files := p.files[seg[2]+"/"+seg[3]+"#"+id]
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		page = max(page, 1)
		lo, hi := min((page-1)*2, len(files)), min(page*2, len(files))
		var values []map[string]any
		for _, f := range files[lo:hi] {
			values = append(values, map[string]any{"type": "diffstat", "status": "modified",
				"old": map[string]string{"path": f}, "new": map[string]string{"path": f}})
		}
		body := map[string]any{"values": values, "pagelen": 2, "page": page}
		if hi < len(files) {
			body["next"] = fmt.Sprintf("%s/bb/repositories/%s/%s/diffstat/%s?page=%d", p.srv.URL, seg[2], seg[3], seg[5], page+1)
		}
		_ = json.NewEncoder(w).Encode(body)
	default:
		http.NotFound(w, r)
	}
}

func (p *providerStub) setFail(v bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.fail = v
}

func (p *providerStub) calls() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.auth...)
}

func (p *providerStub) filter() PRFilter {
	return PRFilter{APIBase: func(provider, _ string) (string, error) {
		if provider == ProviderGitHub {
			return p.srv.URL + "/gh", nil
		}
		return p.srv.URL + "/bb", nil
	}}
}

func ghPR(action, htmlURL string, n int) []byte {
	b, _ := json.Marshal(map[string]any{"action": action, "number": n,
		"pull_request": map[string]any{"number": n},
		"repository":   map[string]any{"full_name": "x/y", "html_url": htmlURL, "clone_url": htmlURL + ".git"}})
	return b
}

func bbPR(fullName string, id int) []byte {
	b, _ := json.Marshal(map[string]any{"actor": map[string]any{"type": "user"},
		"pullrequest": map[string]any{"id": id, "type": "pullrequest"},
		"repository": map[string]any{"type": "repository", "full_name": fullName,
			"links": map[string]any{"html": map[string]string{"href": "https://bitbucket.org/" + fullName}}}})
	return b
}

func ghHeaders(event string) http.Header { return http.Header{"X-Github-Event": {event}} }
func bbHeaders(event string) http.Header { return http.Header{"X-Event-Key": {event}} }

func testFilters() []RepoFilter {
	return []RepoFilter{
		{GitRepository: "app", URL: "https://github.com/acme/app.git", Path: "services/billing",
			Auth: &RepoAuth{Credential: gitToken, Scheme: "basic", Username: "x-access-token"}},
		{GitRepository: "bb-app", URL: "https://bitbucket.org/acme/bb-app", Path: "services/billing",
			Auth: &RepoAuth{Credential: gitToken, Scheme: "basic", Username: "x-token-auth"}},
		{GitRepository: "docs", URL: "https://github.com/acme/docs"},
	}
}

func secrets(k SecretKey) ([]byte, bool) {
	if k == gitToken {
		return []byte(gitTokenValue), true
	}
	return nil, false
}

func TestPRFilterDecide(t *testing.T) {
	p := newProviderStub(t)
	many := make([]string, 0, 230)
	for i := range 230 {
		many = append(many, fmt.Sprintf("other/f%03d.go", i))
	}
	p.files["acme/app#7"] = []string{"README.md", "services/billing/api.go"}
	p.files["acme/app#8"] = []string{"README.md", "services/billing-old/x.go", "services/billingx"}
	p.files["acme/app#9"] = append(append([]string(nil), many...), "services/billing") // third page; the path itself
	p.files["acme/bb-app#3"] = []string{"a", "b", "c", "services/billing/x/y.go"}      // second page
	p.files["acme/bb-app#4"] = []string{"a", "b", "c", "services/bill"}
	f := p.filter()

	cases := []struct {
		name    string
		h       http.Header
		body    []byte
		forward bool
		reason  string
	}{
		{"GitHub match", ghHeaders("pull_request"), ghPR("opened", "https://github.com/acme/app", 7), true, ""},
		{"GitHub match on a later page", ghHeaders("pull_request"), ghPR("opened", "https://github.com/Acme/App", 9), true, ""},
		{"GitHub no file under the path", ghHeaders("pull_request"), ghPR("opened", "https://github.com/acme/app", 8), false, FilterReasonNoFile},
		{"GitHub synchronize", ghHeaders("pull_request"), ghPR("synchronize", "https://github.com/acme/app", 7), false, FilterReasonEvent},
		{"GitHub push", ghHeaders("push"), []byte(`{"ref":"refs/heads/main"}`), false, FilterReasonEvent},
		{"GitHub ping", ghHeaders("ping"), []byte(`{"zen":"x"}`), false, FilterReasonEvent},
		{"GitHub other repository", ghHeaders("pull_request"), ghPR("opened", "https://github.com/acme/other", 7), false, FilterReasonRepository},
		{"GitHub repository without path", ghHeaders("pull_request"), ghPR("opened", "https://github.com/acme/docs", 1), true, ""},
		{"Bitbucket match (redirect, second page)", bbHeaders("pullrequest:created"), bbPR("acme/bb-app", 3), true, ""},
		{"Bitbucket no file under the path", bbHeaders("pullrequest:created"), bbPR("acme/bb-app", 4), false, FilterReasonNoFile},
		{"Bitbucket updated", bbHeaders("pullrequest:updated"), bbPR("acme/bb-app", 3), false, FilterReasonEvent},
		{"Bitbucket push", bbHeaders("repo:push"), []byte(`{"push":{}}`), false, FilterReasonEvent},
		{"Bitbucket other repository", bbHeaders("pullrequest:created"), bbPR("acme/other", 3), false, FilterReasonRepository},
		{"no provider headers", http.Header{}, ghPR("opened", "https://github.com/acme/app", 7), false, FilterReasonEvent},
		{"not JSON", ghHeaders("pull_request"), []byte("x"), false, FilterReasonEvent},
	}
	for _, c := range cases {
		d, err := f.Decide(context.Background(), testFilters(), c.h, c.body, secrets)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if d.Forward != c.forward || d.Reason != c.reason {
			t.Errorf("%s: %+v, want forward %v reason %q", c.name, d, c.forward, c.reason)
		}
	}
	// x-access-token / x-token-auth credentials are sent as Bearer.
	for _, a := range p.calls() {
		if a != "Bearer "+gitTokenValue {
			t.Fatalf("Authorization %q", a)
		}
	}
}

func TestPRFilterErrors(t *testing.T) {
	p := newProviderStub(t)
	p.setFail(true)
	f := p.filter()
	if _, err := f.Decide(context.Background(), testFilters(), ghHeaders("pull_request"), ghPR("opened", "https://github.com/acme/app", 7), secrets); err == nil {
		t.Error("API 401: no error")
	}
	if _, err := f.Decide(context.Background(), testFilters(), bbHeaders("pullrequest:created"), bbPR("acme/bb-app", 3), secrets); err == nil {
		t.Error("Bitbucket API 401: no error")
	}
	none := func(SecretKey) ([]byte, bool) { return nil, false }
	p.setFail(false)
	if _, err := f.Decide(context.Background(), testFilters(), ghHeaders("pull_request"), ghPR("opened", "https://github.com/acme/app", 7), none); err == nil {
		t.Error("missing credential: no error")
	}
}

// A redirect off the API host is not followed: the repository credential
// (here a custom header, which Go would carry to another host) stays on the
// provider API; a redirect on the API host is followed (Bitbucket diffstat).
func TestPRFilterRedirectOffAPIHost(t *testing.T) {
	var leaked []string
	var mu sync.Mutex
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		leaked = append(leaked, r.Header.Get("X-Token"))
		mu.Unlock()
		_ = json.NewEncoder(w).Encode([]map[string]string{{"filename": "services/billing/a.go"}})
	}))
	t.Cleanup(other.Close)
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+r.URL.Path, http.StatusFound)
	}))
	t.Cleanup(api.Close)
	f := PRFilter{APIBase: func(string, string) (string, error) { return api.URL, nil }}
	filters := []RepoFilter{{GitRepository: "app", URL: "https://github.com/acme/app", Path: "services/billing",
		Auth: &RepoAuth{Credential: gitToken, Scheme: "header", HeaderName: "X-Token"}}}
	d, err := f.Decide(context.Background(), filters, ghHeaders("pull_request"), ghPR("opened", "https://github.com/acme/app", 7), secrets)
	if err == nil || d.Forward {
		t.Errorf("redirect off the API host: %+v, %v; want an error", d, err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(leaked) != 0 {
		t.Errorf("credential sent to another host: %q", leaked)
	}
}

func TestAuthHeader(t *testing.T) {
	cases := []struct {
		a      RepoAuth
		header string
		want   string
	}{
		{RepoAuth{Credential: gitToken, Scheme: "bearer"}, "Authorization", "Bearer " + gitTokenValue},
		{RepoAuth{Credential: gitToken, Scheme: "basic", Username: "x-token-auth"}, "Authorization", "Bearer " + gitTokenValue},
		{RepoAuth{Credential: gitToken, Scheme: "basic", Username: "me@example.com"}, "Authorization", "Basic bWVAZXhhbXBsZS5jb206Q0FOQVJZLWdpdC10b2tlbg=="},
		{RepoAuth{Credential: gitToken, Scheme: "header", HeaderName: "PRIVATE-TOKEN"}, "Private-Token", gitTokenValue},
		{RepoAuth{Credential: gitToken, Scheme: "header", HeaderName: "Authorization", Format: "token {{value}}"}, "Authorization", "token " + gitTokenValue},
	}
	for _, c := range cases {
		h, err := authHeader(&c.a, secrets)
		if err != nil || h.Get(c.header) != c.want {
			t.Errorf("%+v: %v %v", c.a, h, err)
		}
	}
}

func TestDefaultAPIBase(t *testing.T) {
	cases := []struct{ provider, url, want string }{
		{ProviderGitHub, "https://github.com/acme/app.git", "https://api.github.com"},
		{ProviderGitHub, "https://GitHub.com/acme/app", "https://api.github.com"},
		{ProviderGitHub, "https://ghe.example.com/acme/app", "https://ghe.example.com/api/v3"},
		{ProviderBitbucket, "https://bitbucket.org/acme/app.git", "https://api.bitbucket.org/2.0"},
	}
	for _, c := range cases {
		if got, err := DefaultAPIBase(c.provider, c.url); err != nil || got != c.want {
			t.Errorf("%s %s: %q %v", c.provider, c.url, got, err)
		}
	}
	if _, err := DefaultAPIBase(ProviderBitbucket, "https://git.example.com/scm/p/r.git"); err == nil {
		t.Error("Bitbucket Data Center host accepted")
	}
}

func TestPathUnder(t *testing.T) {
	for f, want := range map[string]bool{
		"src": true, "src/a.go": true, "src/x/y": true, "/src/a": true,
		"srcx": false, "sr": false, "a/src/b": false, "": false,
	} {
		if pathUnder(f, "src") != want {
			t.Errorf("%q: want %v", f, want)
		}
	}
}

// End to end through the handler: a verified delivery to a filtered route
// is forwarded only on a match; otherwise 202 without an upstream call; an
// API failure is 502; an unsigned delivery is still 401 before any API call.
func TestHandlerPRFilter(t *testing.T) {
	p := newProviderStub(t)
	p.files["acme/app#7"] = []string{"services/billing/api.go"}
	p.files["acme/app#8"] = []string{"README.md"}
	p.files["acme/bb-app#3"] = []string{"services/billing/api.go"}
	p.files["acme/bb-app#4"] = []string{"README.md"}
	up := fakea2a.New(t)
	rt := testTable()
	rt.Upstream = up.URL()
	rt.Routes = append(rt.Routes, Route{Endpoint: "ep-hook", RuntimeAgent: "at-filter-stub-a", Worker: "at-filter",
		UpstreamPath: "/ep-hook/at-filter-stub-a", Filters: testFilters()})
	tab := mustParse(t, rt, bothSides)
	if s := tab.Secrets(); s[len(s)-1] != gitToken {
		t.Fatalf("secrets %v: the filter credential is not watched", s)
	}
	sec := map[SecretKey][]byte{gitToken: []byte(gitTokenValue)}
	for k, v := range testSecrets {
		sec[k] = v
	}
	h := NewHandler(HandlerConfig{
		Side:           SideInternal,
		Table:          func() *Table { return tab },
		Secret:         func(k SecretKey) ([]byte, bool) { v, ok := sec[k]; return v, ok },
		Authenticators: Authenticators(),
		Filter:         StripFilter{},
		Identity:       JWTForwarder{Key: func() ([]byte, error) { return signingKey, nil }, Now: func() time.Time { return time.Unix(1_800_000_000, 0) }},
		Logger:         slog.New(slog.NewTextHandler(io.Discard, nil)),
		PRFilter:       p.filter(),
	})
	srv := httptest.NewServer(h)
	defer srv.Close()

	send := func(body []byte, hdr http.Header, sign bool) (int, string) {
		req, _ := http.NewRequest(http.MethodPost, srv.URL+"/ep-hook/at-filter-stub-a", strings.NewReader(string(body)))
		for k, v := range hdr {
			req.Header[k] = v
		}
		if sign {
			mac := hmac.New(sha256.New, hookSecret())
			mac.Write(body)
			sig := "sha256=" + hex.EncodeToString(mac.Sum(nil))
			if hdr.Get("X-Event-Key") != "" {
				req.Header.Set("X-Hub-Signature", sig) // Bitbucket Cloud
			} else {
				req.Header.Set("X-Hub-Signature-256", sig)
			}
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = res.Body.Close() }()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}

	cases := []struct {
		name    string
		body    []byte
		h       http.Header
		sign    bool
		status  int
		forward bool
	}{
		{"GitHub match", ghPR("opened", "https://github.com/acme/app", 7), ghHeaders("pull_request"), true, 200, true},
		{"GitHub no match", ghPR("opened", "https://github.com/acme/app", 8), ghHeaders("pull_request"), true, 202, false},
		{"GitHub push", []byte(`{"ref":"x"}`), ghHeaders("push"), true, 202, false},
		{"Bitbucket match", bbPR("acme/bb-app", 3), bbHeaders("pullrequest:created"), true, 200, true},
		{"Bitbucket no match", bbPR("acme/bb-app", 4), bbHeaders("pullrequest:created"), true, 202, false},
		{"unsigned", ghPR("opened", "https://github.com/acme/app", 7), ghHeaders("pull_request"), false, 401, false},
	}
	for _, c := range cases {
		before, apiBefore := len(up.Requests()), len(p.calls())
		status, body := send(c.body, c.h, c.sign)
		if status != c.status {
			t.Errorf("%s: status %d, want %d (%s)", c.name, status, c.status, body)
		}
		if got := len(up.Requests()) > before; got != c.forward {
			t.Errorf("%s: forwarded %v, want %v", c.name, got, c.forward)
		}
		if status == 202 && !strings.Contains(body, `"forwarded":false`) {
			t.Errorf("%s: body %s", c.name, body)
		}
		if !c.sign && len(p.calls()) != apiBefore {
			t.Errorf("%s: provider API called before authentication", c.name)
		}
	}
	// The forwarded request carries no signature header.
	for _, r := range up.Requests() {
		if r.Header.Get("X-Hub-Signature") != "" || r.Header.Get("X-Hub-Signature-256") != "" {
			t.Errorf("signature forwarded: %v", r.Header)
		}
	}

	p.setFail(true)
	if status, body := send(ghPR("opened", "https://github.com/acme/app", 7), ghHeaders("pull_request"), true); status != http.StatusBadGateway ||
		!strings.Contains(body, ProblemTypeBase+"filterLookup") {
		t.Errorf("API failure: %d %s", status, body)
	}
}

// Release 0.2 security check (adc-eye.5.3): a Bitbucket diffstat "next" link
// off the API host is not followed, so the repository credential stays on
// the provider API.
func TestPRFilterBitbucketNextOffAPIHost(t *testing.T) {
	var leaked []string
	var mu sync.Mutex
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		leaked = append(leaked, r.Header.Get("Authorization"))
		mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{"values": []any{}})
	}))
	t.Cleanup(other.Close)
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"values": []any{}, "next": other.URL + "/2.0/page2"})
	}))
	t.Cleanup(api.Close)
	f := PRFilter{APIBase: func(string, string) (string, error) { return api.URL, nil }}
	d, err := f.Decide(context.Background(), testFilters(), bbHeaders("pullrequest:created"), bbPR("acme/bb-app", 3), secrets)
	if err == nil || d.Forward {
		t.Errorf("next link off the API host: %+v, %v; want an error", d, err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(leaked) != 0 {
		t.Errorf("credential sent to another host: %q", leaked)
	}
}

// Release 0.2 security check (adc-eye.5.3): when the provider API fails, the
// 502 answer names no repository, credential or provider detail, and neither
// the answer nor the proxy log carries the repository credential, even if
// the provider echoes it.
func TestHandlerPRFilterFailureLeaksNothing(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "bad credentials: "+r.Header.Get("Authorization"), http.StatusUnauthorized)
	}))
	t.Cleanup(api.Close)
	rt := testTable()
	rt.Upstream = fakea2a.New(t).URL()
	rt.Routes = append(rt.Routes, Route{Endpoint: "ep-hook", RuntimeAgent: "at-filter-stub-a", Worker: "at-filter",
		UpstreamPath: "/ep-hook/at-filter-stub-a", Filters: testFilters()})
	tab := mustParse(t, rt, bothSides)
	sec := map[SecretKey][]byte{gitToken: []byte(gitTokenValue)}
	for k, v := range testSecrets {
		sec[k] = v
	}
	var logs strings.Builder
	var logMu sync.Mutex
	h := NewHandler(HandlerConfig{
		Side:           SideInternal,
		Table:          func() *Table { return tab },
		Secret:         func(k SecretKey) ([]byte, bool) { v, ok := sec[k]; return v, ok },
		Authenticators: Authenticators(),
		Filter:         StripFilter{},
		Identity:       JWTForwarder{Key: func() ([]byte, error) { return signingKey, nil }},
		Logger:         slog.New(slog.NewJSONHandler(lockedWriter{&logMu, &logs}, nil)),
		PRFilter:       PRFilter{APIBase: func(string, string) (string, error) { return api.URL, nil }},
	})
	body := ghPR("opened", "https://github.com/acme/app", 7)
	mac := hmac.New(sha256.New, hookSecret())
	mac.Write(body)
	req := httptest.NewRequest(http.MethodPost, "/ep-hook/at-filter-stub-a", strings.NewReader(string(body)))
	req.Header.Set("X-GitHub-Event", "pull_request")
	req.Header.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	for _, leak := range []string{gitTokenValue, "acme", "bad credentials", gitToken.Secret} {
		if strings.Contains(rec.Body.String(), leak) {
			t.Errorf("502 answer contains %q: %s", leak, rec.Body)
		}
	}
	logMu.Lock()
	defer logMu.Unlock()
	if strings.Contains(logs.String(), gitTokenValue) || strings.Contains(logs.String(), "bad credentials") {
		t.Errorf("log carries the provider answer or the credential: %s", logs.String())
	}
	if !strings.Contains(logs.String(), "pull request filter failed") {
		t.Errorf("no log line for the failure: %s", logs.String())
	}
}

type lockedWriter struct {
	mu *sync.Mutex
	b  *strings.Builder
}

func (w lockedWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.b.Write(p)
}
