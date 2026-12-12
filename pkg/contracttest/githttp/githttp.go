// Package githttp is an in-process git server for tests: one bare repository
// served over git's smart HTTP protocol by "git http-backend" (docs/07 §1.2
// "git-http", docs/10 §2). It needs the git command on PATH and nothing else;
// it listens on a loopback port chosen by the system.
//
// The server can commit to the repository behind the client's back, and can
// do so at the moment a push arrives, which is how the edit-conflict tests of
// docs/00 §19.5 (A-31) produce a concurrent commit. It has no other hooks: no
// authentication, no rejected pushes, no stalls.
//
// Limit: requests go through Go's CGI handler, which refuses chunked request
// bodies. git sends a push chunked only above http.postBuffer (1 MiB), far
// more than a test repository holds.
package githttp

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
)

// Branch is the branch the server-side commits go to and the repository's
// default branch.
const Branch = "main"

const repoName = "repo.git"

// Server is one bare repository served over smart HTTP.
type Server struct {
	t    testing.TB
	root string // parent directory of the bare repository
	git  string // path of the git command
	http *httptest.Server

	mu         sync.Mutex
	seq        int
	beforePush func()
}

// New starts a server with an empty repository (no commits) whose default
// branch is Branch. The server stops when the test ends.
func New(t testing.TB) *Server {
	t.Helper()
	gitPath, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("githttp: the git command is required: %v", err)
	}
	s := &Server{t: t, root: t.TempDir(), git: gitPath}
	s.Git("init", "--quiet", "--bare", "--initial-branch="+Branch)
	s.Git("config", "http.receivepack", "true")

	backend := &cgi.Handler{
		Path: gitPath,
		Args: []string{"http-backend"},
		Env: []string{
			"GIT_PROJECT_ROOT=" + s.root,
			"GIT_HTTP_EXPORT_ALL=1",
			"GIT_CONFIG_GLOBAL=" + os.DevNull,
			"GIT_CONFIG_NOSYSTEM=1",
		},
		Stderr: io.Discard,
	}
	s.http = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// A push starts with the ref advertisement for git-receive-pack.
		if strings.HasSuffix(r.URL.Path, "/info/refs") && r.URL.Query().Get("service") == "git-receive-pack" {
			s.mu.Lock()
			hook := s.beforePush
			s.beforePush = nil
			s.mu.Unlock()
			if hook != nil {
				hook()
			}
		}
		backend.ServeHTTP(w, r)
	}))
	t.Cleanup(s.http.Close)
	return s
}

// URL returns the clone URL of the repository.
func (s *Server) URL() string { return s.http.URL + "/" + repoName }

// BeforeNextPush registers f to run once, when the next push arrives and
// before the server answers it. A Commit made by f moves the branch under the
// pushing client, so its push is rejected as not fast-forward.
func (s *Server) BeforeNextPush(f func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.beforePush = f
}

// Head returns the commit Branch points to, or "" while the repository has no
// commit.
func (s *Server) Head() string {
	out, err := s.run(nil, nil, "rev-parse", "--verify", "--quiet", "refs/heads/"+Branch)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// Commit commits directly to Branch in the server's repository and returns
// the new commit. files maps a path to its new content; a nil content deletes
// the path. Other files stay as they are.
func (s *Server) Commit(message string, files map[string][]byte) string {
	s.t.Helper()
	s.mu.Lock()
	s.seq++
	index := filepath.Join(s.root, fmt.Sprintf("index-%d", s.seq))
	s.mu.Unlock()
	defer func() { _ = os.Remove(index) }()
	env := []string{"GIT_INDEX_FILE=" + index}

	parent := s.Head()
	if parent != "" {
		s.mustRun(env, nil, "read-tree", parent)
	}
	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		if files[p] == nil {
			// Mode 0 removes the path (update-index --remove needs a work tree).
			s.mustRun(env, []byte("0 0000000000000000000000000000000000000000\t"+p+"\n"), "update-index", "--index-info")
			continue
		}
		blob := strings.TrimSpace(s.mustRun(nil, files[p], "hash-object", "-w", "--stdin"))
		s.mustRun(env, nil, "update-index", "--add", "--cacheinfo", "100644,"+blob+","+p)
	}
	treeSHA := strings.TrimSpace(s.mustRun(env, nil, "write-tree"))
	args := []string{"commit-tree", treeSHA, "-m", message}
	if parent != "" {
		args = append(args, "-p", parent)
	}
	commit := strings.TrimSpace(s.mustRun(nil, nil, args...))
	s.mustRun(nil, nil, "update-ref", "refs/heads/"+Branch, commit)
	return commit
}

// Git runs a git command in the server's repository and returns its standard
// output; the test fails if the command fails. Tests use it to look at what
// was pushed, e.g. Git("log", "-1", "--format=%B", githttp.Branch).
func (s *Server) Git(args ...string) string {
	s.t.Helper()
	return s.mustRun(nil, nil, args...)
}

func (s *Server) mustRun(env []string, stdin []byte, args ...string) string {
	s.t.Helper()
	out, err := s.run(env, stdin, args...)
	if err != nil {
		s.t.Fatalf("githttp: %v", err)
	}
	return out
}

func (s *Server) run(env []string, stdin []byte, args ...string) (string, error) {
	cmd := exec.Command(s.git, args...)
	cmd.Dir = s.root
	// A fixed environment: the caller's git configuration, identity and
	// proxy settings play no role.
	cmd.Env = append([]string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + s.root,
		"GIT_DIR=" + filepath.Join(s.root, repoName),
		"GIT_CONFIG_GLOBAL=" + os.DevNull,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=githttp", "GIT_AUTHOR_EMAIL=githttp@example.invalid",
		"GIT_COMMITTER_NAME=githttp", "GIT_COMMITTER_EMAIL=githttp@example.invalid",
	}, env...)
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}
