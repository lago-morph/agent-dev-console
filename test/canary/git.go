package main

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// scanRepo scans every object reachable from any ref of the local git
// repository at dir: commits and annotated tags (the whole object: headers
// and message), trees (the file names) and blobs. An object is scanned once.
// An object of a commit is reported with the oldest commit that holds it; an
// object that only a tag reaches is reported with its own id. It writes one
// line per match to out and returns the number of matches and the number of
// objects scanned.
func scanRepo(dir string, out io.Writer) (matches, objects int, err error) {
	env, err := gitEnv(dir)
	if err != nil {
		return 0, 0, err
	}
	s := &repoScan{dir: dir, env: env, out: out, seen: map[string]bool{}}

	// Fails with git's own message when dir is not a git repository.
	if _, err := s.git("rev-parse", "--git-dir"); err != nil {
		return 0, 0, err
	}
	if s.objects, err = s.startCatFile(); err != nil {
		return 0, 0, err
	}
	defer func() { _ = s.objects.close() }()

	// First the commits, oldest first, each followed by the trees and blobs
	// that it adds: these are reported with their commit.
	tips, err := s.git("rev-list", "--all", "--no-walk")
	if err != nil {
		return 0, 0, err
	}
	if len(tips) > 0 {
		if err := s.walk(true, tips, "rev-list", "--objects", "--in-commit-order", "--reverse", "--stdin"); err != nil {
			return s.matches, len(s.seen), err
		}
	}
	// Then everything else a ref reaches: annotated tags, and trees and blobs
	// that a tag points at without a commit.
	if err := s.walk(false, nil, "rev-list", "--all", "--objects"); err != nil {
		return s.matches, len(s.seen), err
	}
	return s.matches, len(s.seen), s.objects.close()
}

type repoScan struct {
	dir     string
	env     []string
	out     io.Writer
	objects *catFile
	seen    map[string]bool // object ids already scanned
	matches int
}

// walk runs a `git rev-list --objects` command and scans every object it
// lists that was not scanned before. Its output is one line per object:
// "<id>" for a commit, "<id> <path>" for a tree or blob, "<id> <name>" for a
// tag.
func (s *repoScan) walk(inCommitOrder bool, stdin []byte, args ...string) error {
	cmd := s.command(args...)
	cmd.Stdin = bytes.NewReader(stdin)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("git %s: %w", args[0], err)
	}
	scanErr := s.scanObjects(bufio.NewReader(stdout), inCommitOrder)
	if scanErr != nil {
		_ = cmd.Process.Kill()
	}
	waitErr := cmd.Wait()
	if scanErr != nil {
		return scanErr
	}
	if waitErr != nil {
		return fmt.Errorf("git %s: %w: %s", args[0], waitErr, strings.TrimSpace(stderr.String()))
	}
	return nil
}

func (s *repoScan) scanObjects(list *bufio.Reader, inCommitOrder bool) error {
	commit := ""
	for {
		line, err := list.ReadString('\n')
		if err != nil && err != io.EOF {
			return fmt.Errorf("git rev-list: %w", err)
		}
		if id, path, _ := strings.Cut(strings.TrimSuffix(line, "\n"), " "); id != "" && !s.seen[id] {
			s.seen[id] = true
			if err := s.scanObject(id, path, &commit, inCommitOrder); err != nil {
				return err
			}
		}
		if err == io.EOF {
			return nil
		}
	}
}

func (s *repoScan) scanObject(id, path string, commit *string, inCommitOrder bool) error {
	kind, content, err := s.objects.read(id)
	if err != nil {
		return err
	}
	holder := "object=" + id
	if *commit != "" {
		holder = "commit=" + *commit
	}
	var where string
	switch kind {
	case "commit":
		if inCommitOrder {
			*commit = id
		}
		where = "commit=" + id + " message"
	case "tag":
		where = "tag=" + id + " message"
	case "tree":
		// The tree object holds the names of its entries.
		where = fmt.Sprintf("%s tree=%q filename", holder, redact(path))
	default:
		where = fmt.Sprintf("%s path=%q", holder, redact(path))
	}
	for _, f := range scan(content) {
		s.matches++
		if _, err := fmt.Fprintf(s.out, "git %s %s\n", where, f); err != nil {
			return err
		}
	}
	return nil
}

// Variables that point git at another repository or change which objects it
// sees (`git rev-parse --local-env-vars`, and the ceiling set below).
var gitLocalEnv = map[string]bool{
	"GIT_ALTERNATE_OBJECT_DIRECTORIES": true, "GIT_CONFIG": true, "GIT_CONFIG_PARAMETERS": true,
	"GIT_CONFIG_COUNT": true, "GIT_OBJECT_DIRECTORY": true, "GIT_DIR": true, "GIT_WORK_TREE": true,
	"GIT_IMPLICIT_WORK_TREE": true, "GIT_GRAFT_FILE": true, "GIT_INDEX_FILE": true,
	"GIT_NO_REPLACE_OBJECTS": true, "GIT_REPLACE_REF_BASE": true, "GIT_PREFIX": true,
	"GIT_SHALLOW_FILE": true, "GIT_COMMON_DIR": true, "GIT_CEILING_DIRECTORIES": true,
}

// gitEnv is the environment of every git child process: the repository is
// the one at dir (not one named by the caller's environment, and not one in a
// directory above dir), and refs/replace does not hide an object.
func gitEnv(dir string) ([]string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	if abs, err = filepath.EvalSymlinks(abs); err != nil {
		return nil, err
	}
	var env []string
	for _, kv := range os.Environ() {
		if name, _, _ := strings.Cut(kv, "="); !gitLocalEnv[name] {
			env = append(env, kv)
		}
	}
	return append(env, "GIT_NO_REPLACE_OBJECTS=1", "GIT_CEILING_DIRECTORIES="+filepath.Dir(abs)), nil
}

func (s *repoScan) command(args ...string) *exec.Cmd {
	cmd := exec.Command("git", append([]string{"-C", s.dir}, args...)...)
	cmd.Env = s.env
	return cmd
}

func (s *repoScan) git(args ...string) ([]byte, error) {
	cmd := s.command(args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

// catFile is one `git cat-file --batch` process that returns object contents.
type catFile struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout *bufio.Reader
	closed bool
}

func (s *repoScan) startCatFile() (*catFile, error) {
	cmd := s.command("cat-file", "--batch")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("git cat-file: %w", err)
	}
	return &catFile{cmd: cmd, stdin: stdin, stdout: bufio.NewReader(stdout)}, nil
}

// read returns the type (commit, tag, tree or blob) and the content of an object.
func (c *catFile) read(object string) (string, []byte, error) {
	if _, err := io.WriteString(c.stdin, object+"\n"); err != nil {
		return "", nil, fmt.Errorf("git cat-file %s: %w", object, err)
	}
	// <object> SP <type> SP <size> LF <contents> LF
	header, err := c.stdout.ReadString('\n')
	if err != nil {
		return "", nil, fmt.Errorf("git cat-file %s: %w", object, err)
	}
	fields := strings.Fields(header)
	if len(fields) != 3 {
		return "", nil, fmt.Errorf("git cat-file %s: unexpected answer %q", object, strings.TrimSpace(header))
	}
	size, err := strconv.Atoi(fields[2])
	if err != nil {
		return "", nil, fmt.Errorf("git cat-file %s: unexpected answer %q", object, strings.TrimSpace(header))
	}
	content := make([]byte, size+1)
	if _, err := io.ReadFull(c.stdout, content); err != nil {
		return "", nil, fmt.Errorf("git cat-file %s: %w", object, err)
	}
	return fields[1], content[:size], nil
}

func (c *catFile) close() error {
	if c.closed {
		return nil
	}
	c.closed = true
	if err := c.stdin.Close(); err != nil {
		return err
	}
	if err := c.cmd.Wait(); err != nil {
		return fmt.Errorf("git cat-file: %w", err)
	}
	return nil
}
