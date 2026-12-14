package gitops

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
)

// gitError is a failed git command. Its text holds git's standard error,
// which never contains the credential (it is passed in the environment as an
// HTTP header, never in the URL).
type gitError struct {
	args     []string
	exitCode int
	stderr   string
}

func (e *gitError) Error() string {
	return fmt.Sprintf("git %s: exit %d: %s", strings.Join(e.args, " "), e.exitCode, strings.TrimSpace(e.stderr))
}

// result is the output of one git command.
type result struct {
	stdout, stderr string
	exitCode       int
}

// git runs one git command in the local clone. A non-zero exit status is an
// error unless it is listed in okCodes; then the caller reads exitCode.
func (w *Writer) git(ctx context.Context, opts runOpts, args ...string) (result, error) {
	cmd := exec.CommandContext(ctx, w.cfg.Git, args...)
	cmd.Dir = w.cfg.Dir
	cmd.Env = append(w.baseEnv(), opts.env...)
	if opts.remote {
		env, err := w.authEnv()
		if err != nil {
			return result{}, err
		}
		cmd.Env = append(cmd.Env, env...)
	}
	if opts.stdin != nil {
		cmd.Stdin = bytes.NewReader(opts.stdin)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	res := result{stdout: stdout.String(), stderr: stderr.String()}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return res, &errs.TimeoutError{Op: "git " + args[0]}
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		res.exitCode = exitErr.ExitCode()
		for _, ok := range opts.okCodes {
			if ok == res.exitCode {
				return res, nil
			}
		}
		return res, &gitError{args: args, exitCode: res.exitCode, stderr: res.stderr}
	}
	if err != nil {
		return res, fmt.Errorf("git %s: %w", args[0], err)
	}
	return res, nil
}

type runOpts struct {
	stdin   []byte
	env     []string
	remote  bool // the command talks to the remote: add the credential
	okCodes []int
}

// baseEnv isolates git from the host's and the user's configuration
// (credential helpers, hooks, signing) and never prompts.
func (w *Writer) baseEnv() []string {
	env := []string{
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=" + os.DevNull,
		"GIT_TERMINAL_PROMPT=0",
		"GIT_ASKPASS=",
		"SSH_ASKPASS=",
		"HOME=" + w.cfg.Dir,
		"LC_ALL=C",
		"GIT_AUTHOR_NAME=" + w.cfg.Author.Name,
		"GIT_AUTHOR_EMAIL=" + w.cfg.Author.Email,
		"GIT_COMMITTER_NAME=" + w.cfg.Author.Name,
		"GIT_COMMITTER_EMAIL=" + w.cfg.Author.Email,
	}
	if p, ok := os.LookupEnv("PATH"); ok {
		env = append(env, "PATH="+p)
	}
	return env
}

// authEnv passes the credential as an HTTP Basic Authorization header through
// git's environment configuration, so that it appears neither in a URL, nor
// in a file, nor in an argument list.
func (w *Writer) authEnv() ([]string, error) {
	if w.cfg.Credential == nil {
		return nil, nil
	}
	user, token, err := w.cfg.Credential()
	if err != nil {
		return nil, &errs.UnavailableError{Dependency: errs.DependencyGit}
	}
	basic := base64.StdEncoding.EncodeToString([]byte(user + ":" + token))
	return []string{
		"GIT_CONFIG_COUNT=1",
		"GIT_CONFIG_KEY_0=http.extraHeader",
		"GIT_CONFIG_VALUE_0=Authorization: Basic " + basic,
	}, nil
}

// remoteErr maps the failure of a command that talks to the remote: a
// deadline stays a *errs.TimeoutError, anything else is the git server being
// unavailable to the console (down, refused credentials, no permission).
func remoteErr(err error) error {
	var timeout *errs.TimeoutError
	if errors.As(err, &timeout) {
		return err
	}
	return &unavailable{cause: err}
}

// unavailable is *errs.UnavailableError{git} with its cause kept for logs.
// errors.As finds the *errs.UnavailableError; Unwrap does not expose the
// cause, so exactly one errs type matches.
type unavailable struct{ cause error }

func (u *unavailable) Error() string { return "git is unavailable: " + u.cause.Error() }

func (u *unavailable) As(target any) bool {
	if t, ok := target.(**errs.UnavailableError); ok {
		*t = &errs.UnavailableError{Dependency: errs.DependencyGit}
		return true
	}
	return false
}
