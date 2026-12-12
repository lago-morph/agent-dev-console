package githttp_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lago-morph/agent-dev-console/pkg/contracttest/githttp"
)

// client runs git as a client of the server, in dir, with a fixed
// environment (no user configuration, no proxy).
func client(t *testing.T, dir string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "http.proxy="}, args...)...)
	cmd.Dir = dir
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir(),
		"GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0",
		"GIT_AUTHOR_NAME=client", "GIT_AUTHOR_EMAIL=client@example.invalid",
		"GIT_COMMITTER_NAME=client", "GIT_COMMITTER_EMAIL=client@example.invalid",
	}
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func mustClient(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := client(t, dir, args...)
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return out
}

func clone(t *testing.T, s *githttp.Server) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "clone")
	mustClient(t, "", "clone", "--quiet", s.URL(), dir)
	return dir
}

func commitFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	mustClient(t, dir, "add", name)
	mustClient(t, dir, "commit", "--quiet", "-m", "client: "+name)
	return mustClient(t, dir, "rev-parse", "HEAD")
}

func TestEmptyRepositoryAcceptsAPush(t *testing.T) {
	s := githttp.New(t)
	if head := s.Head(); head != "" {
		t.Fatalf("Head() of a new server = %q, want none", head)
	}
	dir := clone(t, s)
	sha := commitFile(t, dir, "a.txt", "a\n")
	mustClient(t, dir, "push", "--quiet", "origin", "HEAD:"+githttp.Branch)
	if head := s.Head(); head != sha {
		t.Errorf("Head() = %s, want the pushed commit %s", head, sha)
	}
	if got := s.Git("show", githttp.Branch+":a.txt"); got != "a\n" {
		t.Errorf("a.txt on the server = %q", got)
	}
}

func TestServerSideCommit(t *testing.T) {
	s := githttp.New(t)
	first := s.Commit("seed", map[string][]byte{"console/prompts/p.yaml": []byte("one\n"), "README.md": []byte("r\n")})
	second := s.Commit("change", map[string][]byte{"console/prompts/p.yaml": []byte("two\n"), "README.md": nil})
	if s.Head() != second || first == second {
		t.Fatalf("Head() = %s, commits %s and %s", s.Head(), first, second)
	}
	if parent := strings.TrimSpace(s.Git("rev-parse", second+"^")); parent != first {
		t.Errorf("parent of the second commit = %s, want %s", parent, first)
	}
	dir := clone(t, s)
	got, err := os.ReadFile(filepath.Join(dir, "console/prompts/p.yaml"))
	if err != nil || string(got) != "two\n" {
		t.Errorf("cloned file = %q, %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "README.md")); !os.IsNotExist(err) {
		t.Errorf("README.md was deleted on the server but is in the clone (%v)", err)
	}
	if msg := strings.TrimSpace(s.Git("log", "-1", "--format=%s", githttp.Branch)); msg != "change" {
		t.Errorf("commit message = %q", msg)
	}
}

func TestConcurrentCommitInjectedBeforeAPush(t *testing.T) {
	s := githttp.New(t)
	s.Commit("seed", map[string][]byte{"a.txt": []byte("a\n")})
	dir := clone(t, s)
	commitFile(t, dir, "b.txt", "b\n")

	var injected string
	calls := 0
	s.BeforeNextPush(func() {
		calls++
		injected = s.Commit("concurrent", map[string][]byte{"c.txt": []byte("c\n")})
	})
	if out, err := client(t, dir, "push", "--quiet", "origin", "HEAD:"+githttp.Branch); err == nil {
		t.Fatalf("the push succeeded although the branch moved under it:\n%s", out)
	}
	if s.Head() != injected {
		t.Fatalf("Head() = %s, want the injected commit %s", s.Head(), injected)
	}

	// The hook is used up: fetch, merge and push again as git does.
	mustClient(t, dir, "pull", "--quiet", "--no-rebase", "--no-edit", "origin", githttp.Branch)
	mustClient(t, dir, "push", "--quiet", "origin", "HEAD:"+githttp.Branch)
	if calls != 1 {
		t.Errorf("the hook ran %d times, want once", calls)
	}
	for _, f := range []string{"a.txt", "b.txt", "c.txt"} {
		s.Git("cat-file", "-e", githttp.Branch+":"+f)
	}
}
