package egress

import (
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/runtime"
)

func gitRepo(name, url string, auth *v1alpha1.GitAuth) *v1alpha1.GitRepository {
	return &v1alpha1.GitRepository{
		ObjectMeta: metav1.ObjectMeta{Name: name},
		Spec:       v1alpha1.GitRepositorySpec{URL: url, Auth: auth},
	}
}

var gitToken = &runtime.SecretKeyRef{Name: "adc-cred-github-widgets-token", Key: "value", FromCredential: "github-widgets-token"}

// IT-RAG-12: per GitRepository AgentgatewayBackend <c>-git, HTTPRoute <c>-git
// with exactly the rules git-get / git-post (G1 SP-39) on the url path,
// <c>-git-access and, per scheme, <c>-git-cred.
func TestGitRepositoryBearer(t *testing.T) {
	gr := gitRepo("widgets-repo", "https://github.com/acme/widgets", &v1alpha1.GitAuth{Scheme: "bearer"})
	generate(t, testConfig(), runtime.ConnectionDesired{GitRepository: gr, Credential: gitToken, RuntimeAgents: agents}, "gitrepository-bearer")
}

func TestGitRepositoryHeader(t *testing.T) {
	gr := gitRepo("widgets-gitlab", "https://gitlab.example.com/acme/widgets.git", &v1alpha1.GitAuth{Scheme: "header", HeaderName: "PRIVATE-TOKEN"})
	generate(t, testConfig(), runtime.ConnectionDesired{GitRepository: gr, Credential: gitToken, RuntimeAgents: agents[:1]}, "gitrepository-header")
	gr.Spec.Auth.Format = "token {{value}}"
	out, err := New(testConfig(), nil).Connection(runtime.ConnectionDesired{GitRepository: gr, Credential: gitToken, RuntimeAgents: agents[:1]})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out[3].Body), "prefix: 'token '") {
		t.Errorf("format prefix missing in %s:\n%s", out[3].Name, out[3].Body)
	}
}

// Basic: backend.auth into X-ADC-Git-Token, backend-phase transformation
// setting Authorization and removing the temporary header (docs/06 §3.5,
// §9.2; G1 SP-39). The second repository has the same repository name on
// another host and a port.
func TestGitRepositoryBasic(t *testing.T) {
	gr := gitRepo("widgets-fork", "https://git.example.com:8443/other/widgets", &v1alpha1.GitAuth{Scheme: "basic", Username: "x-access-token"})
	generate(t, testConfig(), runtime.ConnectionDesired{GitRepository: gr, Credential: gitToken, RuntimeAgents: agents}, "gitrepository-basic")
}

// No auth (public repository): no credential policy.
func TestGitRepositoryNoAuth(t *testing.T) {
	gr := gitRepo("public", "https://github.com/acme/public", nil)
	out, err := New(testConfig(), nil).Connection(runtime.ConnectionDesired{GitRepository: gr, RuntimeAgents: agents})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, m := range out {
		names = append(names, m.Kind+"/"+m.Name)
	}
	want := "AgentgatewayBackend/public-git HTTPRoute/public-git AgentgatewayPolicy/public-git-access ExternalSecret/adc-gwkeys-public"
	if got := strings.Join(names, " "); got != want {
		t.Errorf("objects = %s, want %s", got, want)
	}
	if _, err := New(testConfig(), nil).Connection(runtime.ConnectionDesired{GitRepository: gr, Credential: gitToken}); err == nil {
		t.Error("resolved Secret without auth: no error")
	}
}

// The username is a CEL string literal: '\' and '"' are escaped.
func TestGitRepositoryBasicUsernameEscaping(t *testing.T) {
	for user, want := range map[string]string{
		"x-access-token": `"Basic " + base64.encode(bytes("x-access-token:" + request.headers["x-adc-git-token"]))`,
		`a"b\c`:          `"Basic " + base64.encode(bytes("a\"b\\c:" + request.headers["x-adc-git-token"]))`,
	} {
		if got := basicExpression(user); got != want {
			t.Errorf("basicExpression(%q) = %s, want %s", user, got, want)
		}
	}
}
