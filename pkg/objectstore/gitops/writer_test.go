package gitops_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/lago-morph/agent-dev-console/pkg/contracttest/githttp"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
	"github.com/lago-morph/agent-dev-console/pkg/objectstore"
	"github.com/lago-morph/agent-dev-console/pkg/objectstore/gitops"
)

var bot = gitops.Identity{Name: "adc-console-bot", Email: "adc-console-bot@noreply.invalid"}

func newWriter(t *testing.T, repoURL string, mod ...func(*gitops.Config)) *gitops.Writer {
	t.Helper()
	cfg := gitops.Config{URL: repoURL, Branch: githttp.Branch, Path: "console", Dir: t.TempDir(), Author: bot, Depth: 50}
	for _, m := range mod {
		m(&cfg)
	}
	w, err := gitops.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func open(t *testing.T, w *gitops.Writer) core.CommitSHA {
	t.Helper()
	head, err := w.Open(context.Background())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	return head
}

func msg(verb, name, actor string) objectstore.CommitMessage {
	return objectstore.CommitMessage{Verb: verb, Kind: "Prompt", Name: name, ActorSubject: actor, ChangeID: "change-" + name, Action: verb, TraceID: "trace"}
}

// commitAndPush makes one change commit from base and merges it.
func commitAndPush(t *testing.T, w *gitops.Writer, base core.CommitSHA, writes map[string][]byte, deletes ...string) (change, head core.CommitSHA, err error) {
	t.Helper()
	ctx := context.Background()
	change, err = w.CommitOnBranch(ctx, base, objectstore.Commit{Writes: writes, Deletes: deletes, Message: msg("update", "x", "sub-alice")})
	if err != nil {
		t.Fatalf("CommitOnBranch: %v", err)
	}
	head, err = w.MergeAndPush(ctx, change)
	return change, head, err
}

func file(t *testing.T, srv *githttp.Server, rev, p string) string {
	t.Helper()
	return srv.Git("show", rev+":"+p)
}

func TestOpenEmptyRepository(t *testing.T) {
	srv := githttp.New(t)
	w := newWriter(t, srv.URL())
	if head := open(t, w); head != "" {
		t.Errorf("Open of an empty repository = %q, want \"\"", head)
	}
	// The first commit has no parent and is pushed as a fast-forward.
	change, head, err := commitAndPush(t, w, "", map[string][]byte{"console/README.md": []byte("hi\n")})
	if err != nil {
		t.Fatalf("MergeAndPush: %v", err)
	}
	if head != change || srv.Head() != string(head) {
		t.Errorf("head %s, change %s, server %s; want all equal", head, change, srv.Head())
	}
	if got := file(t, srv, githttp.Branch, "console/README.md"); got != "hi\n" {
		t.Errorf("README = %q", got)
	}
	// A second Open of the same directory reuses the clone.
	if again := open(t, w); again != head {
		t.Errorf("second Open = %s, want %s", again, head)
	}
}

func TestCommitOnBranchParentAndBranch(t *testing.T) {
	srv := githttp.New(t)
	h0 := core.CommitSHA(srv.Commit("seed", map[string][]byte{"console/prompts/a.yaml": []byte("a\n")}))
	w := newWriter(t, srv.URL())
	if head := open(t, w); head != h0 {
		t.Fatalf("Open = %s, want %s", head, h0)
	}
	change, err := w.CommitOnBranch(context.Background(), h0, objectstore.Commit{
		Writes: map[string][]byte{"console/prompts/b.yaml": []byte("b\n")}, Message: msg("create", "b", "sub-alice"),
	})
	if err != nil {
		t.Fatal(err)
	}
	tree, err := w.ReadTree(context.Background(), change)
	if err != nil {
		t.Fatal(err)
	}
	if string(tree["console/prompts/a.yaml"]) != "a\n" || string(tree["console/prompts/b.yaml"]) != "b\n" || len(tree) != 2 {
		t.Errorf("tree of the change = %v", tree)
	}
	if srv.Head() != string(h0) {
		t.Error("CommitOnBranch pushed")
	}
}

func TestCommitOnBranchRejectsPathsOutsideLayout(t *testing.T) {
	srv := githttp.New(t)
	w := newWriter(t, srv.URL())
	open(t, w)
	for _, p := range []string{"other/x.yaml", "console", "console/../x.yaml", "/console/x.yaml", "console//x.yaml", "consolex/a.yaml"} {
		_, err := w.CommitOnBranch(context.Background(), "", objectstore.Commit{Writes: map[string][]byte{p: []byte("x")}, Message: msg("create", "x", "s")})
		var v *errs.ValidationError
		if !errors.As(err, &v) {
			t.Errorf("path %q: err = %v, want *errs.ValidationError", p, err)
		}
	}
	_, err := w.CommitOnBranch(context.Background(), "", objectstore.Commit{Deletes: []string{"elsewhere"}, Message: msg("delete", "x", "s")})
	var v *errs.ValidationError
	if !errors.As(err, &v) {
		t.Errorf("delete outside: err = %v", err)
	}
}

func TestCommitOnBranchUnknownBase(t *testing.T) {
	srv := githttp.New(t)
	srv.Commit("seed", map[string][]byte{"console/a": []byte("a")})
	w := newWriter(t, srv.URL())
	open(t, w)
	_, err := w.CommitOnBranch(context.Background(), "0123456789abcdef0123456789abcdef01234567", objectstore.Commit{Message: msg("create", "x", "s")})
	var v *errs.ValidationError
	if !errors.As(err, &v) || len(v.Fields) != 1 || v.Fields[0].Code != errs.CodeUnknownCommit {
		t.Errorf("err = %v, want ValidationError UnknownCommit", err)
	}
}

// IT-GOW-06 (r7): subject, trailers, author = committer = gitops.commitAuthor.
func TestCommitMessageAndIdentity(t *testing.T) {
	srv := githttp.New(t)
	w := newWriter(t, srv.URL())
	open(t, w)
	m := objectstore.CommitMessage{
		Verb: "update", Kind: "Worker", Name: "review", ActorSubject: "sub-bob", Summary: "models: +beta",
		ChangeID: "0193aa2c-8e10-7f3b-91a2-b3c4d5e6f702", Action: "update", TraceID: "4bf92f3577b34da6a3ce929d0e0e4736",
	}
	change, err := w.CommitOnBranch(context.Background(), "", objectstore.Commit{Writes: map[string][]byte{"console/workers/id1.yaml": []byte("w\n")}, Message: m})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.MergeAndPush(context.Background(), change); err != nil {
		t.Fatal(err)
	}
	want := "update worker/review by sub-bob\n\nmodels: +beta\n\n" +
		"Console-Actor: sub-bob\nConsole-Change-Id: 0193aa2c-8e10-7f3b-91a2-b3c4d5e6f702\n" +
		"Console-Action: update\nConsole-Trace-Id: 4bf92f3577b34da6a3ce929d0e0e4736\n"
	if got := srv.Git("log", "-1", "--format=%B", string(change)); strings.TrimRight(got, "\n") != strings.TrimRight(want, "\n") {
		t.Errorf("message =\n%s\nwant\n%s", got, want)
	}
	ident := strings.TrimSpace(srv.Git("log", "-1", "--format=%an <%ae>|%cn <%ce>", string(change)))
	if want := "adc-console-bot <adc-console-bot@noreply.invalid>|adc-console-bot <adc-console-bot@noreply.invalid>"; ident != want {
		t.Errorf("author|committer = %q, want %q", ident, want)
	}
	trailers := srv.Git("log", "-1", "--format=%(trailers:key=Console-Actor,valueonly)", string(change))
	if strings.TrimSpace(trailers) != "sub-bob" {
		t.Errorf("git does not parse the Console-Actor trailer: %q", trailers)
	}
}

func TestFormatMessage(t *testing.T) {
	for _, c := range []struct {
		m    objectstore.CommitMessage
		want string
	}{
		{objectstore.CommitMessage{Verb: "init", Name: "console repository", ActorSubject: "console"},
			"init console repository by console\n"},
		{objectstore.CommitMessage{Verb: "regenerate", Name: "generated manifests", ActorSubject: "console", Action: "regenerate", ChangeID: "c1"},
			"regenerate generated manifests by console\n\nConsole-Actor: console\nConsole-Change-Id: c1\nConsole-Action: regenerate\n"},
		{objectstore.CommitMessage{Verb: "delete", Kind: "GitRepository", Name: "widgets", ActorSubject: "oidc|x", Action: "delete", ChangeID: "c2", TraceID: "t"},
			"delete gitrepository/widgets by oidc|x\n\nConsole-Actor: oidc|x\nConsole-Change-Id: c2\nConsole-Action: delete\nConsole-Trace-Id: t\n"},
	} {
		if got := gitops.FormatMessage(c.m); got != c.want {
			t.Errorf("FormatMessage(%+v) =\n%q\nwant\n%q", c.m, got, c.want)
		}
	}
}

// IT-GOW-11: two writes and one delete are a single commit.
func TestAtomicWritesAndDeletes(t *testing.T) {
	srv := githttp.New(t)
	h0 := core.CommitSHA(srv.Commit("seed", map[string][]byte{"console/prompts/old.yaml": []byte("old\n")}))
	w := newWriter(t, srv.URL())
	open(t, w)
	change, head, err := commitAndPush(t, w, h0, map[string][]byte{
		"console/prompts/a.yaml": []byte("a\n"), "console/models/m.yaml": []byte("m\n"),
	}, "console/prompts/old.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if head != change {
		t.Errorf("head %s, want the fast-forward to %s", head, change)
	}
	names := strings.Fields(srv.Git("diff-tree", "--no-commit-id", "--name-status", "-r", string(change)))
	if got := strings.Join(names, " "); got != "A console/models/m.yaml A console/prompts/a.yaml D console/prompts/old.yaml" {
		t.Errorf("change commit = %q", got)
	}
	if n := strings.TrimSpace(srv.Git("rev-list", "--count", string(h0)+".."+string(head))); n != "1" {
		t.Errorf("%s commits pushed, want 1", n)
	}
}

// IT-GOW-02 (r7) / IT-GIT-09: a change from a stale base is merged with the
// commit that moved the branch.
func TestMergeAndPushStaleBaseIsMerged(t *testing.T) {
	srv := githttp.New(t)
	h0 := core.CommitSHA(srv.Commit("seed", map[string][]byte{"console/prompts/a.yaml": []byte("a\n")}))
	w := newWriter(t, srv.URL())
	open(t, w)
	h1 := srv.Commit("foreign", map[string][]byte{"console/prompts/x.yaml": []byte("x\n")})
	change, head, err := commitAndPush(t, w, h0, map[string][]byte{"console/workers/w.yaml": []byte("w\n")})
	if err != nil {
		t.Fatalf("MergeAndPush: %v", err)
	}
	if head == change || srv.Head() != string(head) {
		t.Fatalf("head %s (server %s), change %s: want a merge commit", head, srv.Head(), change)
	}
	if parents := strings.Fields(srv.Git("log", "-1", "--format=%P", string(head))); len(parents) != 2 || parents[0] != h1 || parents[1] != string(change) {
		t.Errorf("merge parents = %v, want [%s %s]", parents, h1, change)
	}
	if file(t, srv, githttp.Branch, "console/prompts/x.yaml") != "x\n" || file(t, srv, githttp.Branch, "console/workers/w.yaml") != "w\n" {
		t.Error("the merged head lacks one of the two changes")
	}
}

const lines = "one\ntwo\nthree\nfour\nfive\nsix\nseven\neight\n"

// IT-GIT-10 / IT-OS-25: the same lines changed on both sides conflict; nothing
// is pushed; the error names the path, the change commit and the target.
func TestMergeAndPushConflict(t *testing.T) {
	srv := githttp.New(t)
	h0 := core.CommitSHA(srv.Commit("seed", map[string][]byte{"console/workers/w.yaml": []byte(lines)}))
	w := newWriter(t, srv.URL())
	open(t, w)
	h1 := srv.Commit("foreign", map[string][]byte{"console/workers/w.yaml": []byte(strings.Replace(lines, "two", "TWO", 1))})
	change, _, err := commitAndPush(t, w, h0, map[string][]byte{"console/workers/w.yaml": []byte(strings.Replace(lines, "two", "zwei", 1))})
	var c *errs.MergeConflictError
	if !errors.As(err, &c) {
		t.Fatalf("err = %v, want *errs.MergeConflictError", err)
	}
	if strings.Join(c.Conflicts, ",") != "console/workers/w.yaml" || c.ChangeCommit != change || string(c.TargetCommit) != h1 {
		t.Errorf("conflict = %+v, want path, change %s, target %s", c, change, h1)
	}
	if srv.Head() != h1 {
		t.Errorf("server head moved to %s", srv.Head())
	}
	if file(t, srv, githttp.Branch, "console/workers/w.yaml") != strings.Replace(lines, "two", "TWO", 1) {
		t.Error("the foreign change was not preserved")
	}
}

// IT-GIT-10 variant: changes to different lines of one file are merged.
func TestMergeAndPushNonOverlappingLines(t *testing.T) {
	srv := githttp.New(t)
	h0 := core.CommitSHA(srv.Commit("seed", map[string][]byte{"console/workers/w.yaml": []byte(lines)}))
	w := newWriter(t, srv.URL())
	open(t, w)
	srv.Commit("foreign", map[string][]byte{"console/workers/w.yaml": []byte(strings.Replace(lines, "one", "ONE", 1))})
	_, _, err := commitAndPush(t, w, h0, map[string][]byte{"console/workers/w.yaml": []byte(strings.Replace(lines, "eight", "EIGHT", 1))})
	if err != nil {
		t.Fatalf("MergeAndPush: %v", err)
	}
	want := strings.Replace(strings.Replace(lines, "one", "ONE", 1), "eight", "EIGHT", 1)
	if got := file(t, srv, githttp.Branch, "console/workers/w.yaml"); got != want {
		t.Errorf("merged file = %q, want %q", got, want)
	}
}

// A push rejected because the branch moved after the merge is retried by
// fetching and merging again (docs/04 §4.2.4; IT-OS-09 r7).
func TestMergeAndPushRetriesRejectedPush(t *testing.T) {
	srv := githttp.New(t)
	h0 := core.CommitSHA(srv.Commit("seed", map[string][]byte{"console/a.yaml": []byte("a\n")}))
	w := newWriter(t, srv.URL())
	open(t, w)
	var foreign string
	srv.BeforeNextPush(func() {
		foreign = srv.Commit("foreign", map[string][]byte{"console/x.yaml": []byte("x\n")})
	})
	change, head, err := commitAndPush(t, w, h0, map[string][]byte{"console/b.yaml": []byte("b\n")})
	if err != nil {
		t.Fatalf("MergeAndPush: %v", err)
	}
	if foreign == "" {
		t.Fatal("the hook did not commit")
	}
	if parents := strings.Fields(srv.Git("log", "-1", "--format=%P", string(head))); len(parents) != 2 || parents[0] != foreign || parents[1] != string(change) {
		t.Errorf("head parents = %v, want [%s %s]", parents, foreign, change)
	}
}

// IT-GOW-03 (r7): two writers with their own clones commit from the same
// parent at the same time; both changes are merged.
func TestMergeAndPushConcurrentWriters(t *testing.T) {
	srv := githttp.New(t)
	srv.Commit("seed", map[string][]byte{"console/seed": []byte("s\n")})
	a, b := newWriter(t, srv.URL()), newWriter(t, srv.URL())
	for i := range 5 {
		ha, hb := open(t, a), open(t, b)
		if ha != hb {
			t.Fatalf("heads differ: %s %s", ha, hb)
		}
		var wg sync.WaitGroup
		errsOut := make([]error, 2)
		for j, w := range []*gitops.Writer{a, b} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				ctx := context.Background()
				change, err := w.CommitOnBranch(ctx, ha, objectstore.Commit{
					Writes:  map[string][]byte{fmt.Sprintf("console/f-%d-%d", i, j): []byte("x\n")},
					Message: msg("create", "x", "s"),
				})
				if err == nil {
					_, err = w.MergeAndPush(ctx, change)
				}
				errsOut[j] = err
			}()
		}
		wg.Wait()
		for j, err := range errsOut {
			if err != nil {
				t.Fatalf("iteration %d writer %d: %v", i, j, err)
			}
		}
		for j := range 2 {
			if got := file(t, srv, githttp.Branch, fmt.Sprintf("console/f-%d-%d", i, j)); got != "x\n" {
				t.Errorf("iteration %d: file of writer %d missing", i, j)
			}
		}
	}
}

func TestAmendReplacesFilesOfTheMerge(t *testing.T) {
	srv := githttp.New(t)
	h0 := core.CommitSHA(srv.Commit("seed", map[string][]byte{"console/generated/t.yaml": []byte("t0\n")}))
	w := newWriter(t, srv.URL())
	open(t, w)
	ctx := context.Background()
	change, err := w.CommitOnBranch(ctx, h0, objectstore.Commit{Writes: map[string][]byte{"console/a.yaml": []byte("a\n")}, Message: msg("create", "a", "s")})
	if err != nil {
		t.Fatal(err)
	}
	m, err := w.Merge(ctx, h0, change)
	if err != nil || !m.FastForward() {
		t.Fatalf("Merge = %+v, %v; want a fast-forward", m, err)
	}
	if same, _ := w.Amend(ctx, m, gitops.Files{}); same.Commit != m.Commit {
		t.Error("an empty Amend changed the result")
	}
	m, err = w.Amend(ctx, m, gitops.Files{Writes: map[string][]byte{"console/generated/u.yaml": []byte("u\n")}, Deletes: []string{"console/generated/t.yaml"}})
	if err != nil {
		t.Fatal(err)
	}
	if m.FastForward() {
		t.Fatal("an amended fast-forward must be a merge commit")
	}
	if err := w.Push(ctx, m); err != nil {
		t.Fatal(err)
	}
	tree, _ := w.ReadTree(ctx, m.Commit)
	if len(tree) != 2 || string(tree["console/generated/u.yaml"]) != "u\n" || string(tree["console/a.yaml"]) != "a\n" {
		t.Errorf("tree = %v", tree)
	}
	if parents := strings.Fields(srv.Git("log", "-1", "--format=%P", githttp.Branch)); len(parents) != 2 || parents[0] != string(h0) || parents[1] != string(change) {
		t.Errorf("parents = %v", parents)
	}
}

func TestReadTree(t *testing.T) {
	srv := githttp.New(t)
	bin := []byte{0, 1, 2, '\n', 0xff}
	h := core.CommitSHA(srv.Commit("seed", map[string][]byte{
		"console/a.yaml": []byte("a\n"), "console/sub/b.bin": bin, "console/empty": {}, "other/c.yaml": []byte("c\n"),
	}))
	w := newWriter(t, srv.URL())
	open(t, w)
	tree, err := w.ReadTree(context.Background(), h)
	if err != nil {
		t.Fatal(err)
	}
	if len(tree) != 3 || string(tree["console/a.yaml"]) != "a\n" || string(tree["console/sub/b.bin"]) != string(bin) || len(tree["console/empty"]) != 0 {
		t.Errorf("ReadTree = %q", tree)
	}
	_, err = w.ReadTree(context.Background(), "0123456789abcdef0123456789abcdef01234567")
	var nf *errs.NotFoundError
	if !errors.As(err, &nf) {
		t.Errorf("ReadTree(unknown) = %v, want *errs.NotFoundError", err)
	}
}

// IT-GOW-01: refused credentials make git unavailable.
func TestUnavailableWhenRefused(t *testing.T) {
	for _, code := range []int{http.StatusUnauthorized, http.StatusForbidden} {
		refuse := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("WWW-Authenticate", `Basic realm="git"`)
			w.WriteHeader(code)
		}))
		w := newWriter(t, refuse.URL+"/repo.git")
		_, err := w.Open(context.Background())
		var u *errs.UnavailableError
		if !errors.As(err, &u) || u.Dependency != errs.DependencyGit {
			t.Errorf("%d: Open = %v, want *errs.UnavailableError{git}", code, err)
		}
		refuse.Close()
	}
}

func TestCredentialSentAsBasicAuth(t *testing.T) {
	srv := githttp.New(t)
	srv.Commit("seed", map[string][]byte{"console/a": []byte("a")})
	target, _ := url.Parse(srv.URL())
	target.Path = ""
	proxy := httputil.NewSingleHostReverseProxy(target)
	var mu sync.Mutex
	var seen []bool
	guard := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		mu.Lock()
		seen = append(seen, ok && u == "x-access-token" && p == "secret-token")
		mu.Unlock()
		if !ok || p != "secret-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		proxy.ServeHTTP(w, r)
	}))
	defer guard.Close()
	w := newWriter(t, guard.URL+"/repo.git", func(c *gitops.Config) {
		c.Credential = func() (string, string, error) { return "x-access-token", "secret-token", nil }
	})
	head := open(t, w)
	if _, _, err := commitAndPush(t, w, head, map[string][]byte{"console/b": []byte("b")}); err != nil {
		t.Fatalf("push through the guard: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	for i, ok := range seen {
		if !ok {
			t.Errorf("request %d without the credential", i)
		}
	}
}

func TestTimeout(t *testing.T) {
	srv := githttp.New(t)
	w := newWriter(t, srv.URL())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := w.Open(ctx)
	var to *errs.TimeoutError
	if !errors.As(err, &to) {
		t.Errorf("Open with a done context = %v, want *errs.TimeoutError", err)
	}
}
