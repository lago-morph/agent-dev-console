// Package gitops is the GitOps writer of the ObjectStore (docs/04 §3.4,
// §4.2.4): a local clone of gitops.branch, change commits on a branch from
// the commit a page was loaded at, git's three-way merge into gitops.branch,
// and the push (docs/00 §19.5 A-31; docs/04 §6.2).
//
// It runs the git command (docs/04 §2 names go-git with the git CLI as the
// fallback; go-git has no three-way merge, which A-31 needs: provisional
// decision, docs/owner-review/2026-12-14-orch/adc-8b9.md). The local clone
// is a bare repository; trees and commits are written with git's plumbing
// commands and a temporary index, so no working tree is checked out.
package gitops

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
	"github.com/lago-morph/agent-dev-console/pkg/objectstore"
)

// Identity is a git author / committer (Helm gitops.commitAuthor).
type Identity struct {
	Name, Email string
}

// Config configures a Writer.
type Config struct {
	// URL is the GitOps repo (Helm gitops.repoUrl).
	URL string
	// Branch is gitops.branch, the target of every merge.
	Branch string
	// Path is gitops.path, the directory the console owns ("console").
	// Commit paths must lie below it.
	Path string
	// Dir is the directory of the local clone (an emptyDir); it is created
	// if missing.
	Dir string
	// Author is author and committer of every commit (gitops.commitAuthor),
	// never the user (docs/05 §8.3).
	Author Identity
	// Depth is the depth of the initial fetch (docs/04 §3.4: 50); 0 fetches
	// the whole history.
	Depth int
	// Credential returns the user name and token for HTTPS; nil sends none.
	// It is called for each command that talks to the remote, so a rotated
	// Secret is picked up.
	Credential func() (user, token string, err error)
	// Git is the git command; "" means "git" from PATH.
	Git string
}

// Writer implements objectstore.GitOpsWriter. Its methods may be called
// concurrently; git commands on the local clone are serialised.
type Writer struct {
	cfg Config
	mu  sync.Mutex
}

var _ objectstore.GitOpsWriter = (*Writer)(nil)

// New returns a Writer. Open must be called before any other method.
func New(cfg Config) (*Writer, error) {
	if cfg.URL == "" || cfg.Branch == "" || cfg.Dir == "" {
		return nil, errors.New("gitops: URL, Branch and Dir are required")
	}
	cfg.Path = strings.Trim(path.Clean("/"+cfg.Path), "/")
	if cfg.Path == "" {
		return nil, errors.New("gitops: Path is required")
	}
	if cfg.Git == "" {
		cfg.Git = "git"
	}
	return &Writer{cfg: cfg}, nil
}

// Path returns gitops.path, cleaned ("console").
func (w *Writer) Path() string { return w.cfg.Path }

// Branch returns gitops.branch.
func (w *Writer) Branch() string { return w.cfg.Branch }

func (w *Writer) remoteRef() string { return "refs/remotes/origin/" + w.cfg.Branch }

// Open creates the local clone (or reuses the one in Dir) and fetches
// gitops.branch, the first time with Depth. It returns the head, "" when the
// remote branch does not exist yet (empty repository). Errors:
// *errs.UnavailableError{git}, *errs.TimeoutError.
func (w *Writer) Open(ctx context.Context) (core.CommitSHA, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := os.MkdirAll(w.cfg.Dir, 0o700); err != nil {
		return "", fmt.Errorf("gitops: %w", err)
	}
	fresh := false
	if _, err := os.Stat(filepath.Join(w.cfg.Dir, "HEAD")); errors.Is(err, os.ErrNotExist) {
		fresh = true
		if _, err := w.git(ctx, runOpts{}, "init", "--quiet", "--bare"); err != nil {
			return "", err
		}
		if _, err := w.git(ctx, runOpts{}, "remote", "add", "origin", w.cfg.URL); err != nil {
			return "", err
		}
	}
	return w.fetch(ctx, fresh && w.cfg.Depth > 0)
}

// Fetch implements objectstore.GitOpsWriter: it updates the local clone and
// returns the head of gitops.branch ("" for an empty repository).
func (w *Writer) Fetch(ctx context.Context) (core.CommitSHA, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.fetch(ctx, false)
}

func (w *Writer) fetch(ctx context.Context, shallow bool) (core.CommitSHA, error) {
	args := []string{"fetch", "--quiet", "--no-tags", "--prune"}
	if shallow {
		args = append(args, "--depth", strconv.Itoa(w.cfg.Depth))
	}
	args = append(args, "origin", "+refs/heads/"+w.cfg.Branch+":"+w.remoteRef())
	if _, err := w.git(ctx, runOpts{remote: true}, args...); err != nil {
		// A missing branch (an empty repository) also fails the fetch;
		// ls-remote tells it from an unreachable server.
		res, lsErr := w.git(ctx, runOpts{remote: true}, "ls-remote", "--heads", "origin", "refs/heads/"+w.cfg.Branch)
		if lsErr != nil {
			return "", remoteErr(lsErr)
		}
		if strings.TrimSpace(res.stdout) != "" {
			return "", remoteErr(err)
		}
		// The remote has no such branch: forget a stale local copy.
		if _, err := w.git(ctx, runOpts{okCodes: []int{1}}, "update-ref", "-d", w.remoteRef()); err != nil {
			return "", err
		}
		return "", nil
	}
	return w.localHead(ctx)
}

// localHead is the fetched head of gitops.branch, "" if there is none.
func (w *Writer) localHead(ctx context.Context) (core.CommitSHA, error) {
	res, err := w.git(ctx, runOpts{okCodes: []int{1}}, "rev-parse", "--verify", "--quiet", w.remoteRef()+"^{commit}")
	if err != nil {
		return "", err
	}
	return core.CommitSHA(strings.TrimSpace(res.stdout)), nil
}

// HasCommit reports whether the commit exists in the local clone.
func (w *Writer) HasCommit(ctx context.Context, c core.CommitSHA) (bool, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.hasCommit(ctx, c)
}

func (w *Writer) hasCommit(ctx context.Context, c core.CommitSHA) (bool, error) {
	if !isSHA(string(c)) {
		return false, nil
	}
	res, err := w.git(ctx, runOpts{okCodes: []int{1, 128}}, "cat-file", "-e", string(c)+"^{commit}")
	if err != nil {
		return false, err
	}
	return res.exitCode == 0, nil
}

// CommitOnBranch implements objectstore.GitOpsWriter. It writes the files of
// c onto the tree of base, commits with base as the only parent (no parent
// when base is "": the first commit of an empty repository) and points the
// local branch adc/change/<commit> at it. Errors: *errs.ValidationError (a
// path outside gitops.path; field "base" with code UnknownCommit when base
// is not in the local clone).
func (w *Writer) CommitOnBranch(ctx context.Context, base core.CommitSHA, c objectstore.Commit) (core.CommitSHA, error) {
	if err := w.checkPaths(c); err != nil {
		return "", err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if base != "" {
		ok, err := w.hasCommit(ctx, base)
		if err != nil {
			return "", err
		}
		if !ok {
			return "", &errs.ValidationError{Fields: []errs.FieldError{{
				Path: "base", Code: errs.CodeUnknownCommit, Message: "commit " + string(base) + " is not known",
			}}}
		}
	}
	files := Files{Writes: c.Writes, Deletes: c.Deletes}
	tree, err := w.writeTree(ctx, string(base), files)
	if err != nil {
		return "", err
	}
	var parents []core.CommitSHA
	if base != "" {
		parents = []core.CommitSHA{base}
	}
	commit, err := w.commitTree(ctx, tree, parents, FormatMessage(c.Message))
	if err != nil {
		return "", err
	}
	if _, err := w.git(ctx, runOpts{}, "update-ref", changeBranch(commit), string(commit)); err != nil {
		return "", err
	}
	return commit, nil
}

func changeBranch(c core.CommitSHA) string { return "refs/heads/adc/change/" + string(c) }

// DropBranch deletes the local branch CommitOnBranch made for a change
// commit; the commit stays in the clone while it is referenced elsewhere.
func (w *Writer) DropBranch(ctx context.Context, change core.CommitSHA) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	_, err := w.git(ctx, runOpts{okCodes: []int{1}}, "update-ref", "-d", changeBranch(change))
	return err
}

// Files is a set of file changes on a tree.
type Files struct {
	Writes  map[string][]byte
	Deletes []string
}

// Empty reports whether f changes nothing.
func (f Files) Empty() bool { return len(f.Writes) == 0 && len(f.Deletes) == 0 }

// checkPaths enforces the precondition of CommitOnBranch: every path is a
// clean relative path below gitops.path (docs/04 §4.2.4).
func (w *Writer) checkPaths(c objectstore.Commit) error {
	var fields []errs.FieldError
	check := func(p string) {
		if !w.underPath(p) {
			fields = append(fields, errs.FieldError{Path: p, Code: "PathOutsideLayout", Message: "not a path below " + w.cfg.Path + "/"})
		}
	}
	for p := range c.Writes {
		check(p)
	}
	for _, p := range c.Deletes {
		check(p)
	}
	if fields == nil {
		return nil
	}
	sort.Slice(fields, func(i, j int) bool { return fields[i].Path < fields[j].Path })
	return &errs.ValidationError{Fields: fields}
}

func (w *Writer) underPath(p string) bool {
	return p != "" && path.Clean(p) == p && !path.IsAbs(p) && strings.HasPrefix(p, w.cfg.Path+"/") &&
		!strings.ContainsAny(p, "\x00\n\t")
}

// writeTree writes the tree of base ("" for the empty tree) with f applied
// and returns its id.
func (w *Writer) writeTree(ctx context.Context, base string, f Files) (string, error) {
	idx, err := os.CreateTemp(w.cfg.Dir, "adc-index-")
	if err != nil {
		return "", fmt.Errorf("gitops: %w", err)
	}
	idxPath := idx.Name()
	_ = idx.Close()
	_ = os.Remove(idxPath) // git creates the index; an empty file is invalid
	defer func() { _ = os.Remove(idxPath) }()
	env := runOpts{env: []string{"GIT_INDEX_FILE=" + idxPath}}

	if base == "" {
		_, err = w.git(ctx, env, "read-tree", "--empty")
	} else {
		_, err = w.git(ctx, env, "read-tree", base)
	}
	if err != nil {
		return "", err
	}
	var info bytes.Buffer
	paths := make([]string, 0, len(f.Writes))
	for p := range f.Writes {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		res, err := w.git(ctx, runOpts{stdin: f.Writes[p]}, "hash-object", "-w", "--stdin")
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&info, "100644 %s\t%s\x00", strings.TrimSpace(res.stdout), p)
	}
	for _, p := range f.Deletes {
		if _, ok := f.Writes[p]; ok {
			continue
		}
		fmt.Fprintf(&info, "0 %s\t%s\x00", zeroSHA, p)
	}
	if info.Len() > 0 {
		if _, err := w.git(ctx, runOpts{stdin: info.Bytes(), env: env.env}, "update-index", "-z", "--index-info"); err != nil {
			return "", err
		}
	}
	res, err := w.git(ctx, env, "write-tree")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(res.stdout), nil
}

const zeroSHA = "0000000000000000000000000000000000000000"

func (w *Writer) commitTree(ctx context.Context, tree string, parents []core.CommitSHA, message string) (core.CommitSHA, error) {
	args := []string{"commit-tree", tree}
	for _, p := range parents {
		args = append(args, "-p", string(p))
	}
	args = append(args, "-F", "-")
	res, err := w.git(ctx, runOpts{stdin: []byte(message)}, args...)
	if err != nil {
		return "", err
	}
	return core.CommitSHA(strings.TrimSpace(res.stdout)), nil
}

// MergeResult is a change commit merged into a target commit, not pushed.
type MergeResult struct {
	Change core.CommitSHA
	// Target is the commit the change was merged into ("" for an empty
	// repository).
	Target core.CommitSHA
	// Commit is the merged commit: Change itself on a fast-forward, else a
	// merge commit with the parents Target and Change.
	Commit core.CommitSHA
	// Conflicts are the paths git could not merge, sorted. Commit then holds
	// git's conflict markers in those files.
	Conflicts []string
}

// FastForward reports whether the merge is a fast-forward.
func (m MergeResult) FastForward() bool { return m.Commit == m.Change }

// Merge merges change into target with git's three-way merge (line-based;
// docs/07 IT-OS-25, IT-GIT-10) and returns the result without pushing it.
// When target is "" or an ancestor of change the merge is a fast-forward
// (provisional R0 decision 20d, bead adc-mee).
func (w *Writer) Merge(ctx context.Context, target, change core.CommitSHA) (MergeResult, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.merge(ctx, target, change)
}

func (w *Writer) merge(ctx context.Context, target, change core.CommitSHA) (MergeResult, error) {
	m := MergeResult{Change: change, Target: target}
	if target == "" {
		m.Commit = change
		return m, nil
	}
	res, err := w.git(ctx, runOpts{okCodes: []int{1}}, "merge-base", "--is-ancestor", string(target), string(change))
	if err != nil {
		return m, err
	}
	if res.exitCode == 0 {
		m.Commit = change
		return m, nil
	}
	res, err = w.git(ctx, runOpts{okCodes: []int{1}}, "merge-tree", "--write-tree", "--name-only", "--no-messages", "-z", string(target), string(change))
	if err != nil {
		return m, err
	}
	fields := strings.Split(strings.TrimRight(res.stdout, "\x00"), "\x00")
	tree := fields[0]
	if res.exitCode == 1 {
		seen := map[string]bool{}
		for _, p := range fields[1:] {
			if p != "" && !seen[p] {
				seen[p] = true
				m.Conflicts = append(m.Conflicts, p)
			}
		}
		sort.Strings(m.Conflicts)
	}
	m.Commit, err = w.commitTree(ctx, tree, []core.CommitSHA{target, change}, w.mergeMessage(change))
	return m, err
}

func (w *Writer) mergeMessage(change core.CommitSHA) string {
	return fmt.Sprintf("merge %s into %s\n", change, w.cfg.Branch)
}

// Amend returns m with f applied to its merged tree: a new merge commit with
// the parents Target and Change (also for a fast-forward, which then becomes
// a merge commit). An empty f returns m unchanged. The ObjectStore uses it to
// replace the generated manifests with the set computed on the merged tree
// (provisional R0 decision 20a, bead adc-mee).
func (w *Writer) Amend(ctx context.Context, m MergeResult, f Files) (MergeResult, error) {
	if f.Empty() {
		return m, nil
	}
	if err := w.checkPaths(objectstore.Commit{Writes: f.Writes, Deletes: f.Deletes}); err != nil {
		return m, err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	tree, err := w.writeTree(ctx, string(m.Commit), f)
	if err != nil {
		return m, err
	}
	parents := []core.CommitSHA{m.Change}
	if m.Target != "" {
		parents = []core.CommitSHA{m.Target, m.Change}
	}
	m.Commit, err = w.commitTree(ctx, tree, parents, w.mergeMessage(m.Change))
	return m, err
}

// ErrPushRejected: the remote branch moved since the target was fetched;
// fetch and merge again (docs/04 §4.2.4).
var ErrPushRejected = errors.New("gitops: push rejected: the remote branch moved")

// Push pushes the merged commit of m to gitops.branch without force. It
// returns ErrPushRejected when the remote branch is no longer at m.Target,
// else *errs.UnavailableError{git} or *errs.TimeoutError on failure.
func (w *Writer) Push(ctx context.Context, m MergeResult) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	res, err := w.git(ctx, runOpts{remote: true, okCodes: []int{1}}, "push", "--porcelain", "origin", string(m.Commit)+":refs/heads/"+w.cfg.Branch)
	if err != nil {
		return remoteErr(err)
	}
	if res.exitCode != 0 {
		// Rejected as not fast-forward, or the server lost the race for
		// its ref lock: either way the branch moved if its head is no
		// longer the target.
		if head, fetchErr := w.fetch(ctx, false); fetchErr == nil && head != m.Target {
			return ErrPushRejected
		}
		return remoteErr(&gitError{args: []string{"push"}, exitCode: res.exitCode, stderr: res.stderr + res.stdout})
	}
	_, err = w.git(ctx, runOpts{}, "update-ref", w.remoteRef(), string(m.Commit))
	return err
}

// MergeAndPush implements objectstore.GitOpsWriter: fetch, merge, push, and
// on a rejected push fetch and merge again. A conflict returns
// *errs.MergeConflictError naming the paths, the change commit and the
// target commit; nothing is pushed. The change branch is dropped.
func (w *Writer) MergeAndPush(ctx context.Context, change core.CommitSHA) (core.CommitSHA, error) {
	defer func() { _ = w.DropBranch(context.WithoutCancel(ctx), change) }()
	for {
		target, err := w.Fetch(ctx)
		if err != nil {
			return "", err
		}
		m, err := w.Merge(ctx, target, change)
		if err != nil {
			return "", err
		}
		if len(m.Conflicts) > 0 {
			return "", ConflictError(m)
		}
		err = w.Push(ctx, m)
		if errors.Is(err, ErrPushRejected) {
			continue
		}
		if err != nil {
			return "", err
		}
		return m.Commit, nil
	}
}

// ConflictError is the A-31 error of a merge with conflicts.
func ConflictError(m MergeResult) *errs.MergeConflictError {
	return &errs.MergeConflictError{
		Conflicts:    append([]string(nil), m.Conflicts...),
		ChangeCommit: m.Change,
		TargetCommit: m.Target,
	}
}

// ReadTree implements objectstore.GitOpsWriter: the files below gitops.path
// at a commit of the local clone, keyed by path. Errors: *errs.NotFoundError
// when the commit is not in the clone.
func (w *Writer) ReadTree(ctx context.Context, at core.CommitSHA) (map[string][]byte, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	ok, err := w.hasCommit(ctx, at)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, &errs.NotFoundError{}
	}
	res, err := w.git(ctx, runOpts{}, "ls-tree", "-r", "-z", "--full-tree", string(at), "--", w.cfg.Path+"/")
	if err != nil {
		return nil, err
	}
	type blob struct{ id, path string }
	var blobs []blob
	for _, entry := range strings.Split(res.stdout, "\x00") {
		// <mode> SP <type> SP <object> TAB <path>
		meta, p, ok := strings.Cut(entry, "\t")
		if !ok {
			continue
		}
		parts := strings.Fields(meta)
		if len(parts) != 3 || parts[1] != "blob" {
			continue
		}
		blobs = append(blobs, blob{id: parts[2], path: p})
	}
	out := make(map[string][]byte, len(blobs))
	if len(blobs) == 0 {
		return out, nil
	}
	var in bytes.Buffer
	for _, b := range blobs {
		in.WriteString(b.id + "\n")
	}
	res, err = w.git(ctx, runOpts{stdin: in.Bytes()}, "cat-file", "--batch")
	if err != nil {
		return nil, err
	}
	data := []byte(res.stdout)
	for _, b := range blobs {
		// <id> SP blob SP <size> LF <content> LF
		nl := bytes.IndexByte(data, '\n')
		if nl < 0 {
			return nil, errors.New("gitops: short cat-file output")
		}
		header := strings.Fields(string(data[:nl]))
		if len(header) != 3 {
			return nil, fmt.Errorf("gitops: cat-file: %q", data[:nl])
		}
		size, err := strconv.Atoi(header[2])
		if err != nil || nl+1+size+1 > len(data) {
			return nil, fmt.Errorf("gitops: cat-file: bad size %q", header[2])
		}
		out[b.path] = data[nl+1 : nl+1+size]
		data = data[nl+1+size+1:]
	}
	return out, nil
}

func isSHA(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// Change is one change commit (not a merge commit) that touched a file.
type Change struct {
	Commit core.CommitSHA
	Time   time.Time // committer time
	// Actor is the commit's Console-Actor trailer (docs/05 §8.3); "" for a
	// commit made outside the console without one.
	Actor string
}

// FileHistory is the first and the last change commit that touched a file.
type FileHistory struct {
	Created, Updated Change
}

// History returns the history of every file below gitops.path that a change
// commit reachable from at touched (FR-033; merge commits are skipped,
// provisional R0 decision 20e, bead adc-mee). With a shallow clone, Created
// is the oldest commit in the clone.
func (w *Writer) History(ctx context.Context, at core.CommitSHA) (map[string]FileHistory, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	ok, err := w.hasCommit(ctx, at)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, &errs.NotFoundError{}
	}
	res, err := w.git(ctx, runOpts{}, "log", "--no-merges", "--no-renames", "--name-only",
		"--format=%x1e%H %ct %(trailers:key="+TrailerActor+",valueonly,separator=%x1f)",
		string(at), "--", w.cfg.Path+"/")
	if err != nil {
		return nil, err
	}
	out := map[string]FileHistory{}
	// Newest first: the first commit seen for a file is its last change,
	// the last one seen its creation.
	for _, chunk := range strings.Split(res.stdout, "\x1e") {
		header, files, _ := strings.Cut(chunk, "\n")
		fields := strings.SplitN(header, " ", 3)
		if len(fields) < 2 {
			continue
		}
		secs, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("gitops: log: %q", header)
		}
		c := Change{Commit: core.CommitSHA(fields[0]), Time: time.Unix(secs, 0).UTC()}
		if len(fields) == 3 {
			// A repeated trailer: the first one counts.
			c.Actor, _, _ = strings.Cut(strings.TrimSpace(fields[2]), "\x1f")
		}
		for _, p := range strings.Split(files, "\n") {
			if p = strings.TrimSpace(p); p == "" {
				continue
			}
			h, seen := out[p]
			if !seen {
				h.Updated = c
			}
			h.Created = c
			out[p] = h
		}
	}
	return out, nil
}

// CheckPush checks that the console may push to gitops.branch (start-up
// check, docs/04 §9.5 step 3): a dry-run push of head, which makes the
// server authorise a push without changing anything. Errors:
// *errs.UnavailableError{git}, *errs.TimeoutError.
func (w *Writer) CheckPush(ctx context.Context, head core.CommitSHA) error {
	if head == "" {
		return nil // an empty repository: the first push is the bootstrap commit
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if _, err := w.git(ctx, runOpts{remote: true}, "push", "--dry-run", "--porcelain", "origin", string(head)+":refs/heads/"+w.cfg.Branch); err != nil {
		return remoteErr(err)
	}
	return nil
}
