package main

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
)

// scanRepo scans every commit reachable from any ref of the local git
// repository at dir: the commit object (headers and message) and every blob
// of its tree. A blob is scanned once and reported with the oldest commit and
// the path that hold it. It writes one line per match to out and returns the
// number of matches.
func scanRepo(dir string, out io.Writer) (int, error) {
	// Fails with git's own message when dir is not a git repository.
	if _, err := git(dir, "rev-parse", "--git-dir"); err != nil {
		return 0, err
	}
	revs, err := git(dir, "rev-list", "--all", "--reverse")
	if err != nil {
		return 0, err
	}

	objects, err := startCatFile(dir)
	if err != nil {
		return 0, err
	}
	defer func() { _ = objects.close() }()

	matches := 0
	seenBlob := map[string]bool{}
	for _, commit := range strings.Fields(string(revs)) {
		body, err := objects.read(commit)
		if err != nil {
			return matches, err
		}
		for _, f := range scan(body) {
			matches++
			if _, err := fmt.Fprintf(out, "git commit=%s message %s\n", commit, f); err != nil {
				return matches, err
			}
		}

		tree, err := git(dir, "ls-tree", "-r", "-z", commit)
		if err != nil {
			return matches, err
		}
		for _, entry := range bytes.Split(tree, []byte{0}) {
			// <mode> SP <type> SP <object> TAB <path>
			meta, path, ok := bytes.Cut(entry, []byte{'\t'})
			fields := strings.Fields(string(meta))
			if !ok || len(fields) != 3 || fields[1] != "blob" || seenBlob[fields[2]] {
				continue
			}
			seenBlob[fields[2]] = true
			content, err := objects.read(fields[2])
			if err != nil {
				return matches, err
			}
			for _, f := range scan(content) {
				matches++
				if _, err := fmt.Fprintf(out, "git commit=%s path=%q %s\n", commit, path, f); err != nil {
					return matches, err
				}
			}
		}
	}
	return matches, objects.close()
}

func git(dir string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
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

func startCatFile(dir string) (*catFile, error) {
	cmd := exec.Command("git", "-C", dir, "cat-file", "--batch")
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

func (c *catFile) read(object string) ([]byte, error) {
	if _, err := io.WriteString(c.stdin, object+"\n"); err != nil {
		return nil, fmt.Errorf("git cat-file %s: %w", object, err)
	}
	// <object> SP <type> SP <size> LF <contents> LF
	header, err := c.stdout.ReadString('\n')
	if err != nil {
		return nil, fmt.Errorf("git cat-file %s: %w", object, err)
	}
	fields := strings.Fields(header)
	if len(fields) != 3 {
		return nil, fmt.Errorf("git cat-file %s: unexpected answer %q", object, strings.TrimSpace(header))
	}
	size, err := strconv.Atoi(fields[2])
	if err != nil {
		return nil, fmt.Errorf("git cat-file %s: unexpected answer %q", object, strings.TrimSpace(header))
	}
	content := make([]byte, size+1)
	if _, err := io.ReadFull(c.stdout, content); err != nil {
		return nil, fmt.Errorf("git cat-file %s: %w", object, err)
	}
	return content[:size], nil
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
