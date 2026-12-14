package store_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"testing"

	"github.com/lago-morph/agent-dev-console/pkg/contracttest/githttp"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
	"github.com/lago-morph/agent-dev-console/pkg/objectstore"
	"github.com/lago-morph/agent-dev-console/pkg/objectstore/gitops"
	"github.com/lago-morph/agent-dev-console/pkg/objectstore/store"
)

func startStore(t *testing.T, repoURL string) (*store.Store, error) {
	t.Helper()
	w, err := gitops.New(gitops.Config{
		URL: repoURL, Branch: githttp.Branch, Path: "console", Dir: t.TempDir(),
		Author: gitops.Identity{Name: "bot", Email: "bot@noreply.invalid"}, Depth: 50,
	})
	if err != nil {
		t.Fatal(err)
	}
	s, err := store.New(store.Config{Writer: w, Codec: testCodec{}, View: view})
	if err != nil {
		t.Fatal(err)
	}
	return s, s.Start(context.Background())
}

func commitCount(srv *githttp.Server) string {
	return strings.TrimSpace(srv.Git("rev-list", "--count", githttp.Branch))
}

// IT-GIT-11: an empty repository gets one init commit (docs/05 §8.2); a
// second start makes none.
func TestStartBootstrapsEmptyPath(t *testing.T) {
	srv := githttp.New(t)
	if _, err := startStore(t, srv.URL()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if n := commitCount(srv); n != "1" {
		t.Fatalf("%s commits, want 1", n)
	}
	if subject := strings.TrimSpace(srv.Git("log", "-1", "--format=%s", githttp.Branch)); subject != "init console repository by console" {
		t.Errorf("subject = %q", subject)
	}
	files := strings.Fields(srv.Git("ls-tree", "-r", "--name-only", githttp.Branch))
	want := []string{
		"console/README.md", "console/connections/.gitkeep", "console/credentials/.gitkeep", "console/endpoints/.gitkeep",
		"console/gitrepositorys/.gitkeep", "console/models/.gitkeep", "console/prompts/.gitkeep", "console/workers/.gitkeep",
	}
	if strings.Join(files, " ") != strings.Join(want, " ") {
		t.Errorf("files = %v, want %v", files, want)
	}
	if !strings.Contains(srv.Git("show", githttp.Branch+":console/README.md"), "do not edit") {
		t.Error("README lacks the do-not-edit notice")
	}
}

func TestStartSecondTimeNoCommit(t *testing.T) {
	srv := githttp.New(t)
	if _, err := startStore(t, srv.URL()); err != nil {
		t.Fatal(err)
	}
	head := srv.Head()
	s, err := startStore(t, srv.URL())
	if err != nil {
		t.Fatal(err)
	}
	if srv.Head() != head {
		t.Error("the second start committed")
	}
	snap, err := s.Head(context.Background())
	if err != nil || string(snap.Commit()) != head {
		t.Errorf("Head = %v, %v; want %s", snap, err, head)
	}
}

// Files outside gitops.path do not count: the path is empty, so the layout
// is committed on top of them.
func TestStartBootstrapsBesideOtherPaths(t *testing.T) {
	srv := githttp.New(t)
	other := srv.Commit("other", map[string][]byte{"apps/x.yaml": []byte("x\n")})
	if _, err := startStore(t, srv.URL()); err != nil {
		t.Fatal(err)
	}
	if parent := strings.TrimSpace(srv.Git("log", "-1", "--format=%P", githttp.Branch)); parent != other {
		t.Errorf("init commit parent = %q, want %s", parent, other)
	}
	if srv.Git("show", githttp.Branch+":apps/x.yaml") != "x\n" {
		t.Error("the other path was changed")
	}
}

// The push permission check: a server that serves fetches but refuses
// pushes fails the start with *errs.UnavailableError{git}.
func TestStartPushRefused(t *testing.T) {
	srv := githttp.New(t)
	srv.Commit("seed", map[string][]byte{"console/README.md": []byte("r\n")})
	target, _ := url.Parse(srv.URL())
	target.Path = ""
	proxy := httputil.NewSingleHostReverseProxy(target)
	readOnly := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "git-receive-pack") || r.URL.Query().Get("service") == "git-receive-pack" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		proxy.ServeHTTP(w, r)
	}))
	defer readOnly.Close()
	_, err := startStore(t, readOnly.URL+"/repo.git")
	var u *errs.UnavailableError
	if !errors.As(err, &u) || u.Dependency != errs.DependencyGit {
		t.Errorf("Start = %v, want *errs.UnavailableError{git}", err)
	}
}

func TestRegenerate(t *testing.T) {
	srv := githttp.New(t)
	s, err := startStore(t, srv.URL())
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	gen := func(objectstore.Snapshot) ([]core.Manifest, error) {
		return []core.Manifest{manifest("console-ns", "ConfigMap", "adc-routes", "routes: []\n")}, nil
	}
	before := srv.Head()
	head, err := s.Regenerate(ctx, gen)
	if err != nil {
		t.Fatal(err)
	}
	if string(head) == before || srv.Head() != string(head) {
		t.Fatalf("Regenerate returned %s; server %s; before %s", head, srv.Head(), before)
	}
	msg := srv.Git("log", "-1", "--format=%B", githttp.Branch)
	for _, want := range []string{"regenerate generated manifests by console\n", "Console-Actor: console\n", "Console-Action: regenerate\n"} {
		if !strings.Contains(msg, want) {
			t.Errorf("message lacks %q:\n%s", want, msg)
		}
	}
	if got := srv.Git("show", githttp.Branch+":console/generated/console-ns/configmap/adc-routes.yaml"); got != "routes: []\n" {
		t.Errorf("routing table = %q", got)
	}
	again, err := s.Regenerate(ctx, gen)
	if err != nil {
		t.Fatal(err)
	}
	if again != head || srv.Head() != string(head) {
		t.Errorf("Regenerate without a difference committed: %s", again)
	}
}
