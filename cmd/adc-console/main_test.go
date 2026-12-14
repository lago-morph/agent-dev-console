package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/lago-morph/agent-dev-console/pkg/contracttest/githttp"
)

// testConfig is a configuration as the chart renders it, for a repo at url.
func testConfig(url string) string {
	return `
namespaces: {runtime: adc-runtime}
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
    defaultTemplate: {name: adc-default-kagent}
  egressGateway: {baseUrl: "http://adc-egress.adc-system.svc.cluster.local:8080", tokenHeader: X-ADC-Gateway-Token}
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
gitRepositories: {cloneRoot: /tmp/repos}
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
	cfg, err := ParseConfig([]byte(testConfig(srv.URL())))
	if err != nil {
		t.Fatal(err)
	}
	c, err := Compose(cfg, Options{Namespace: "adc-system", CloneDir: t.TempDir(), DevFakes: true})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := c.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if got := srv.Git("ls-tree", "--name-only", "main", "console/"); !strings.Contains(got, "README.md") {
		t.Fatalf("initial layout not committed: %q", got)
	}
	api := httptest.NewServer(c.Handler())
	defer api.Close()

	do := func(method, path, body, base string) (*http.Response, string) {
		t.Helper()
		req, _ := http.NewRequest(method, api.URL+path, strings.NewReader(body))
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		if base != "" {
			req.Header.Set("X-ADC-Base-Commit", base)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		var sb strings.Builder
		buf := make([]byte, 4096)
		for {
			n, err := resp.Body.Read(buf)
			sb.Write(buf[:n])
			if err != nil {
				break
			}
		}
		return resp, sb.String()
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
	if resp, body := do("GET", "/api/v1/workers/review/endpoints", "", ""); resp.StatusCode != 200 || !strings.Contains(body, "https://agents.internal.example.com/ep-open/review-alpha") {
		t.Errorf("E37: %d %s", resp.StatusCode, body)
	}
}

func TestComposeRequiresDevFakes(t *testing.T) {
	cfg, err := ParseConfig([]byte(testConfig("https://git.example.com/repo.git")))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Compose(cfg, Options{Namespace: "adc-system", CloneDir: t.TempDir()}); err == nil || !strings.Contains(err.Error(), "--dev-fakes") {
		t.Errorf("Compose without --dev-fakes: %v", err)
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
