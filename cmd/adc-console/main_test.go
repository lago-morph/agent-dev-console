package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/lago-morph/agent-dev-console/pkg/contracttest/githttp"
	"github.com/lago-morph/agent-dev-console/pkg/contracttest/mockoidc"
	"github.com/lago-morph/agent-dev-console/pkg/credentials"
)

// testConfig is a configuration as the chart renders it, for a repo at url.
func testConfig(url string) string {
	return testConfigFor(url, "https://idp.example.com", "https://console.example.com")
}

// testConfigFor is testConfig with the IdP issuer and console URL.
func testConfigFor(url, issuer, console string) string {
	return strings.NewReplacer("ISSUER", issuer, "https://console.example.com", console).Replace(baseConfig(url))
}

func baseConfig(url string) string {
	return `
namespaces: {runtime: adc-runtime}
auth:
  oidc: {issuerURL: "` + "ISSUER" + `", clientID: adc-console, groupsClaim: groups}
  adminGroup: adc-admins
gitops:
  repoUrl: ` + url + `
  branch: main
  path: console
  commitAuthor: {name: adc-console-bot, email: adc-console-bot@noreply.invalid}
  fetchInterval: 30s
runtime:
  adapter: kagent
  kagent:
    harness: {name: adc-kagent, image: registry.example.com/adc/kagent-harness:1}
    defaultTemplate: {name: adc-default-kagent, spec: {tools: []}}
  egressGateway: {name: adc-egress, listenerPort: 8080}
endpoints:
  external: {url: "https://console.example.com"}
inbound:
  internal:
    baseUrl: https://agents.internal.example.com
  external:
    baseUrl: https://api.example.com
    ingress:
      gateway: {name: adc-edge, namespace: adc-system, sectionName: https}
      hostname: api.example.com
    dns: {provider: external-dns, zone: example.com}
  proxy:
    instances:
    - {name: adc-inbound, sides: [internal, external], ports: {internal: 8080, external: 8081, ops: 9090}}
  ingressGateway: {name: adc-ingress, listenerPort: 8080}
  kagentBackend: {name: adc-kagent-a2a}
models:
  commonFields:
  - {name: stream, type: boolean, default: true}
  providers:
    anthropic:
      models: [claude-haiku-5-5, claude-sonnet-5-5]
      fields:
      - {name: maxTokens, type: integer}
defaults:
  worker: {permissions: {adminEdit: false, adminConnect: false}}
  prompt: {permissions: {adminEdit: false, adminConnect: false}}
  model: {permissions: {adminEdit: true, adminConnect: false}}
  connection: {permissions: {adminEdit: true, adminConnect: false}}
  gitrepository: {permissions: {adminEdit: true, adminConnect: false}}
  credential: {permissions: {adminEdit: true, adminConnect: false}}
  endpoint: {permissions: {adminEdit: true, adminConnect: false}, internal: true, external: false}
secrets:
  storeRef: {kind: ClusterSecretStore, name: adc-store}
  remoteKeyPrefix: "adc/"
gitRepositories: {cloneRoot: /data/adc/repos}
`
}

// creates are one object of every kind, in dependency order.
var creates = []struct{ plural, body string }{
	{"credentials", `{"metadata":{"name":"anthropic-key"},"spec":{"type":"api-key"},"value":{"data":"sk-test-1"}}`},
	{"models", `{"metadata":{"name":"alpha"},"spec":{"provider":"anthropic","modelId":"claude-sonnet-5-5","baseUrl":"https://api.anthropic.com","credentialRef":{"name":"anthropic-key"},"fields":{"maxTokens":1024}}}`},
	{"prompts", `{"metadata":{"name":"base"},"spec":{"text":"You review code."}}`},
	{"connections", `{"metadata":{"name":"github-api"},"spec":{"egress":{"origins":[{"name":"api","origin":"https://api.github.com","rules":[{"path":"/repos","methods":["GET"]}]}]}}}`},
	{"gitrepositories", `{"metadata":{"name":"repo"},"spec":{"url":"https://github.com/example/repo","auth":{"scheme":"bearer","secretRef":{"name":"git-token","key":"token"}}}}`},
	{"endpoints", `{"metadata":{"name":"ep-open"},"spec":{"type":"open"}}`},
	{"workers", `{"metadata":{"name":"review"},"spec":{"systemPrompt":[{"promptRef":{"name":"base"}}],"modelRefs":[{"name":"alpha"}],"connectionRefs":[{"name":"github-api"}],"gitRepositoryRefs":[{"name":"repo"}],"endpointRefs":[{"name":"ep-open"}]}}`},
}

// TestServeAgainstGitHTTP starts the composed console against a git server
// and creates and reads one object of every kind through the API: one
// commit each on the branch.
func TestServeAgainstGitHTTP(t *testing.T) {
	srv := githttp.New(t)
	idp := mockoidc.New(t)
	idp.SetClaims(map[string]any{"groups": []string{"adc-admins"}})
	kube := fake.NewClientset()
	_, api, client := startConsole(t, srv, idp, kube)
	if got := srv.Git("ls-tree", "--name-only", "main", "console/"); !strings.Contains(got, "README.md") {
		t.Fatalf("initial layout not committed: %q", got)
	}
	if resp, body := get(t, client, api+"/api/v1/me"); resp.StatusCode != 200 || !strings.Contains(body, `"role":"admin"`) {
		t.Fatalf("me after login: %d %s", resp.StatusCode, body)
	}

	do := func(method, path, body, base string) (*http.Response, string) {
		t.Helper()
		req, _ := http.NewRequest(method, api+path, strings.NewReader(body))
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		if base != "" {
			req.Header.Set("X-ADC-Base-Commit", base)
		}
		return send(t, client, req)
	}

	for _, cr := range creates {
		before := srv.Head()
		resp, body := do("POST", "/api/v1/"+cr.plural, cr.body, before)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("create %s: %d %s", cr.plural, resp.StatusCode, body)
		}
		if n := strings.TrimSpace(srv.Git("rev-list", "--count", "--first-parent", before+"..main")); n != "1" {
			t.Errorf("create %s: %s new commits on main, want 1", cr.plural, n)
		}
		name := cr.body[strings.Index(cr.body, `"name":"`)+8:]
		name = name[:strings.Index(name, `"`)]
		if resp, body := do("GET", "/api/v1/"+cr.plural+"/"+name, "", ""); resp.StatusCode != 200 || !strings.Contains(body, `"name":"`+name+`"`) {
			t.Errorf("read %s/%s: %d %s", cr.plural, name, resp.StatusCode, body)
		}
	}
	files := srv.Git("ls-tree", "-r", "--name-only", "main", "console/")
	for _, want := range []string{"console/workers/", "console/models/", "console/generated/"} {
		if !strings.Contains(files, want) {
			t.Errorf("no %s in the branch:\n%s", want, files)
		}
	}
	// The kagent adapter generated the Runtime Agent review-alpha of the
	// Worker review with its one Model alpha (docs/06 §3.6, §9.1).
	generated := srv.Git("grep", "-h", "-e", "^kind: Agent$", "-e", "name: review-alpha$", "-e", "name: adc-model-alpha$", "main", "--", "console/generated/")
	for _, want := range []string{"kind: Agent", "name: review-alpha", "name: adc-model-alpha"} {
		if !strings.Contains(generated, want) {
			t.Errorf("no %q in the generated manifests:\n%s", strings.TrimSpace(want), generated)
		}
	}
	// The real CredentialStore (C12) wrote the value to Secret
	// adc-push-<cred-id> in the console namespace, and displays it back.
	secs, err := kube.CoreV1().Secrets("adc-system").List(context.Background(), metav1.ListOptions{LabelSelector: credentials.LabelCredential})
	if err != nil || len(secs.Items) != 1 || !strings.HasPrefix(secs.Items[0].Name, "adc-push-") || string(secs.Items[0].Data[credentials.ValueKey]) != "sk-test-1" {
		t.Errorf("value Secret: %v %+v", err, secs)
	}
	if resp, body := do("POST", "/api/v1/credentials/anthropic-key/value:display", "", ""); resp.StatusCode != 200 || !strings.Contains(body, "sk-test-1") {
		t.Errorf("display: %d %s", resp.StatusCode, body)
	}
	if resp, body := do("GET", "/api/v1/workers/review/endpoints", "", ""); resp.StatusCode != 200 || !strings.Contains(body, "https://agents.internal.example.com/ep-open/review-alpha") {
		t.Errorf("E37: %d %s", resp.StatusCode, body)
	}
}

// TestComposeRejectsUnknownAdapter: runtime.adapter other than kagent is a
// start-up error naming the key.
func TestComposeRejectsUnknownAdapter(t *testing.T) {
	idp := mockoidc.New(t)
	cfg, err := ParseConfig([]byte(strings.Replace(testConfigFor("https://git.example.com/repo.git", idp.Issuer(), "https://console.example.com"),
		"adapter: kagent", "adapter: other", 1)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Compose(context.Background(), cfg, Options{Namespace: "adc-system", CloneDir: t.TempDir(), OIDCClient: idp.Client(), Kube: fake.NewClientset()}); err == nil || !strings.Contains(err.Error(), "runtime.adapter") {
		t.Errorf("Compose with runtime.adapter other: %v", err)
	}
}

// TestComposeNeedsCluster: without a Kubernetes client the console uses the
// in-cluster one, and outside a cluster start-up fails naming it.
func TestComposeNeedsCluster(t *testing.T) {
	t.Setenv("KUBERNETES_SERVICE_HOST", "")
	t.Setenv("KUBERNETES_SERVICE_PORT", "")
	idp := mockoidc.New(t)
	cfg, err := ParseConfig([]byte(testConfigFor("https://git.example.com/repo.git", idp.Issuer(), "https://console.example.com")))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Compose(context.Background(), cfg, Options{Namespace: "adc-system", CloneDir: t.TempDir(), OIDCClient: idp.Client()}); err == nil || !strings.Contains(err.Error(), "CredentialStore") {
		t.Errorf("Compose outside a cluster: %v", err)
	}
}

func TestConfigRequiredKeys(t *testing.T) {
	_, err := ParseConfig([]byte(strings.Replace(testConfig("x"), "runtime: adc-runtime", `runtime: ""`, 1)))
	if err == nil || !strings.Contains(err.Error(), "namespaces.runtime") {
		t.Errorf("missing namespaces.runtime: %v", err)
	}
}

func TestHealth(t *testing.T) {
	var ready atomic.Bool
	h := healthHandler(&ready)
	for _, c := range []struct {
		path   string
		ready  bool
		status int
	}{{"/healthz", false, 200}, {"/readyz", false, 503}, {"/readyz", true, 200}} {
		ready.Store(c.ready)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", c.path, nil))
		if w.Code != c.status {
			t.Errorf("%s (ready %t): %d, want %d", c.path, c.ready, w.Code, c.status)
		}
	}
}

// startConsole composes and starts the console against the git server and
// the IdP (credential values in kube), serves it on a local port (its external URL) and returns a
// client logged in through the IdP's authorization code flow.
func startConsole(t *testing.T, srv *githttp.Server, idp *mockoidc.Provider, kube kubernetes.Interface) (*Console, string, *http.Client) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	base := "http://" + l.Addr().String()
	cfg, err := ParseConfig([]byte(testConfigFor(srv.URL(), idp.Issuer(), base)))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	c, err := Compose(ctx, cfg, Options{Namespace: "adc-system", CloneDir: t.TempDir(), OIDCClient: idp.Client(), Kube: kube})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Start(ctx); err != nil {
		t.Fatal(err)
	}
	hs := &httptest.Server{Listener: l, Config: &http.Server{Handler: c.Handler()}}
	hs.Start()
	t.Cleanup(hs.Close)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	if resp, body := get(t, client, base+"/auth/login?returnTo=/workers"); resp.StatusCode != 200 && resp.StatusCode != 404 {
		t.Fatalf("login: %d %s", resp.StatusCode, body)
	} else if resp.Request.URL.Path != "/workers" {
		t.Fatalf("login ended at %s", resp.Request.URL)
	}
	return c, base, client
}

func get(t *testing.T, client *http.Client, url string) (*http.Response, string) {
	t.Helper()
	req, _ := http.NewRequest("GET", url, nil)
	return send(t, client, req)
}

func send(t *testing.T, client *http.Client, req *http.Request) (*http.Response, string) {
	t.Helper()
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp, string(b)
}

// TestLoginRoles: a login without the admin group is a user, who may not
// create a Model (adminEdit kind default) under the real PolicyEngine;
// without a login the API is 401.
func TestLoginRoles(t *testing.T) {
	srv, idp := githttp.New(t), mockoidc.New(t)
	idp.SetClaims(map[string]any{"sub": "alice", "groups": []string{"devs"}})
	_, api, client := startConsole(t, srv, idp, fake.NewClientset())
	if resp, body := get(t, client, api+"/api/v1/me"); resp.StatusCode != 200 || !strings.Contains(body, `"role":"user"`) || !strings.Contains(body, `"subject":"alice"`) {
		t.Fatalf("me: %d %s", resp.StatusCode, body)
	}
	req, _ := http.NewRequest("POST", api+"/api/v1/models", strings.NewReader(`{"metadata":{"name":"m"},"spec":{"provider":"anthropic","modelId":"claude-sonnet-5-5","baseUrl":"https://api.anthropic.com","secretRef":{"name":"k","key":"v"}}}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-ADC-Base-Commit", srv.Head())
	if resp, body := send(t, client, req); resp.StatusCode != 403 {
		t.Errorf("user creates a Model: %d %s", resp.StatusCode, body)
	}
	if resp, _ := get(t, http.DefaultClient, api+"/api/v1/me"); resp.StatusCode != 401 {
		t.Errorf("anonymous: %d", resp.StatusCode)
	}
}
