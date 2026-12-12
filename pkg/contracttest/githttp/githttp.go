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
// Errors of the server's own git commands mark the test failed with t.Errorf
// (never t.Fatalf, which must not run on the HTTP server's goroutine).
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

const (
	repoName = "repo.git"
	zeroSHA  = "0000000000000000000000000000000000000000"
)

// Server is one bare repository served over smart HTTP.
type Server struct {
	t    testing.TB
	root string // parent directory of the bare repository
	git  string // path of the git command
	http *httptest.Server

	commitMu sync.Mutex // one server-side Commit at a time

	mu         sync.Mutex
	seq        int
	failures   int // errors reported with fail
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
	for _, args := range [][]string{
		{"init", "--quiet", "--bare", "--initial-branch=" + Branch},
		{"config", "http.receivepack", "true"},
	} {
		if _, err := s.run(nil, nil, args...); err != nil {
			t.Fatalf("githttp: %v", err)
		}
	}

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
			before := s.failures
			s.mu.Unlock()
			if hook != nil {
				hook()
			}
			s.mu.Lock()
			failed := s.failures != before
			s.mu.Unlock()
			if failed {
				// The error is already reported to the test (fail).
				http.Error(w, "githttp: the BeforeNextPush hook failed", http.StatusInternalServerError)
				return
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
// pushing client, so its push is rejected as not fast-forward. f runs on the
// server's goroutine: it may call Commit, Head and Git, and must not call
// t.Fatal or t.FailNow. If a call of f fails, the push is answered with 500.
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
// the path. Other files stay as they are. On an error the test is marked
// failed (t.Errorf, so Commit may be called from a BeforeNextPush hook) and
// Commit returns "".
func (s *Server) Commit(message string, files map[string][]byte) string {
	s.t.Helper()
	s.commitMu.Lock()
	defer s.commitMu.Unlock()
	// The branch is moved only if it still points to the commit this one was
	// built on, so a push that lands in between is never overwritten: the
	// commit is then built again on the new head.
	var err error
	for attempt := 0; attempt < 5; attempt++ {
		var commit string
		var moved bool
		if commit, moved, err = s.commit(message, files); err == nil && !moved {
			return commit
		}
		if err != nil {
			break
		}
		err = fmt.Errorf("%s moved under every attempt to commit", Branch)
	}
	s.fail(err)
	return ""
}

// commit builds one commit on the current head and moves Branch to it. moved
// reports that Branch changed meanwhile and nothing was written to it.
func (s *Server) commit(message string, files map[string][]byte) (commit string, moved bool, err error) {
	s.mu.Lock()
	s.seq++
	index := filepath.Join(s.root, fmt.Sprintf("index-%d", s.seq))
	s.mu.Unlock()
	defer func() { _ = os.Remove(index) }()
	env := []string{"GIT_INDEX_FILE=" + index}

	parent := s.Head()
	if parent != "" {
		if _, err := s.run(env, nil, "read-tree", parent); err != nil {
			return "", false, err
		}
	}
	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		if files[p] == nil {
			// Mode 0 removes the path (update-index --remove needs a work tree).
			if _, err := s.run(env, []byte("0 "+zeroSHA+"\t"+p+"\n"), "update-index", "--index-info"); err != nil {
				return "", false, err
			}
			continue
		}
		blob, err := s.run(nil, files[p], "hash-object", "-w", "--stdin")
		if err != nil {
			return "", false, err
		}
		if _, err := s.run(env, nil, "update-index", "--add", "--cacheinfo", "100644,"+strings.TrimSpace(blob)+","+p); err != nil {
			return "", false, err
		}
	}
	treeSHA, err := s.run(env, nil, "write-tree")
	if err != nil {
		return "", false, err
	}
	args := []string{"commit-tree", strings.TrimSpace(treeSHA), "-m", message}
	old := zeroSHA // update-ref: the ref must not exist yet
	if parent != "" {
		args = append(args, "-p", parent)
		old = parent
	}
	out, err := s.run(nil, nil, args...)
	if err != nil {
		return "", false, err
	}
	commit = strings.TrimSpace(out)
	if _, err := s.run(nil, nil, "update-ref", "refs/heads/"+Branch, commit, old); err != nil {
		if s.Head() != parent {
			return "", true, nil
		}
		return "", false, err
	}
	return commit, false, nil
}

// Git runs a git command in the server's repository and returns its standard
// output. Tests use it to look at what was pushed, e.g.
// Git("log", "-1", "--format=%B", githttp.Branch). If the command fails the
// test is marked failed (t.Errorf) and Git returns "".
func (s *Server) Git(args ...string) string {
	s.t.Helper()
	out, err := s.run(nil, nil, args...)
	if err != nil {
		s.fail(err)
		return ""
	}
	return out
}

// fail reports an error to the test. It uses t.Errorf, which, unlike
// t.Fatalf, may be called from the HTTP server's goroutine.
func (s *Server) fail(err error) {
	s.t.Helper()
	s.mu.Lock()
	s.failures++
	s.mu.Unlock()
	s.t.Errorf("githttp: %v", err)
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
