// Package smoke holds the self-test of the slice smoke runner (run.sh, lib.sh,
// ../Makefile). It needs no cluster: the checks are the fixtures in testdata/,
// kubectl is a stand-in on PATH and the scanner is a stand-in, except in the
// tests that build the real test/canary. See README.md.
package smoke

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const testContext = "kind-agent-dev-console-selftest"

// The stand-in for kubectl: writes its arguments, one call per line, to
// $KUBECTL_CALLS. "logs" prints the file named by $KUBECTL_LOG_FILE if set and
// fails if $KUBECTL_LOGS_FAIL is set; "get pod never-there" fails.
const kubectlStandIn = `#!/usr/bin/env bash
printf '%s\n' "$*" >>"$KUBECTL_CALLS"
case " $* " in
  *" logs "*)
    [ -z "${KUBECTL_LOGS_FAIL:-}" ] || { echo "stand-in kubectl: logs failed" >&2; exit 1; }
    if [ -n "${KUBECTL_LOG_FILE:-}" ]; then cat "$KUBECTL_LOG_FILE"; else echo "a log line"; fi ;;
  *" never-there "*) exit 1 ;;
esac
`

// The stand-in for the scanner: writes its arguments to $SCANNER_CALLS and
// exits with $SCANNER_STATUS.
const scannerStandIn = `#!/usr/bin/env bash
printf '%s\n' "$*" >>"$SCANNER_CALLS"
exit "${SCANNER_STATUS:-0}"
`

type harness struct {
	t            *testing.T
	dir          string
	kubectlCalls string
	scannerCalls string
	env          map[string]string
}

// newHarness prepares the stand-ins, an empty GitOps repository and a full
// set of inputs for slice 1.
func newHarness(t *testing.T) *harness {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(bin, "kubectl"), kubectlStandIn, 0o755)
	scanner := filepath.Join(dir, "scanner")
	writeFile(t, scanner, scannerStandIn, 0o755)

	repo := filepath.Join(dir, "gitops.git")
	gitInit(t, repo)
	git(t, repo, "-c", "user.name=self-test", "-c", "user.email=self-test@noreply.invalid",
		"commit", "--quiet", "--allow-empty", "-m", "a commit")
	testdata, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{
		t:            t,
		dir:          dir,
		kubectlCalls: filepath.Join(dir, "kubectl.calls"),
		scannerCalls: filepath.Join(dir, "scanner.calls"),
	}
	h.env = map[string]string{
		"PATH":             bin + string(os.PathListSeparator) + os.Getenv("PATH"),
		"KUBECTL_CALLS":    h.kubectlCalls,
		"SCANNER_CALLS":    h.scannerCalls,
		"SMOKE_DIR":        testdata,
		"SMOKE_CANARY_BIN": scanner,
		"SLICE":            "1",
		"CONTEXT":          testContext,
		"GITOPS_REPO":      repo,
		"NAMESPACE":        "ns-of-the-test",
		"CONSOLE":          "deployment/console-of-the-test",
		"PROXY":            "deployment/proxy-of-the-test",
		"LOGS":             "kubectl",
	}
	return h
}

func gitInit(t *testing.T, dir string) {
	t.Helper()
	if out, err := exec.Command("git", "init", "--quiet", dir).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func writeFile(t *testing.T, name, content string, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(name, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

// run runs a command with the harness environment and returns standard
// output, standard error and the exit status.
func (h *harness) run(name string, args ...string) (string, string, int) {
	h.t.Helper()
	cmd := exec.Command(name, args...)
	// The inputs of the runner must come from h.env only.
	for _, kv := range os.Environ() {
		key, _, _ := strings.Cut(kv, "=")
		if _, set := h.env[key]; set {
			continue
		}
		switch key {
		case "SLICE", "CONTEXT", "GITOPS_REPO", "NAMESPACE", "CONSOLE", "PROXY", "LOGS",
			"SMOKE_DIR", "SMOKE_CANARY_BIN", "MAKEFLAGS", "MAKELEVEL", "MFLAGS":
			continue
		}
		cmd.Env = append(cmd.Env, kv)
	}
	for k, v := range h.env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	status := 0
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		status = exit.ExitCode()
	} else if err != nil {
		h.t.Fatalf("%s: %v", name, err)
	}
	return stdout.String(), stderr.String(), status
}

func (h *harness) smoke() (string, string, int)  { return h.run("bash", "run.sh", "smoke") }
func (h *harness) canary() (string, string, int) { return h.run("bash", "run.sh", "canary") }

func lines(s string) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func (h *harness) calls(file string) []string {
	h.t.Helper()
	b, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		h.t.Fatal(err)
	}
	return lines(string(b))
}

// wantLines checks the result lines of the runner: every line of standard
// output that starts with PASS, FAIL or SLICE, the elapsed time left out.
func wantLines(t *testing.T, stdout string, want ...string) {
	t.Helper()
	elapsed := regexp.MustCompile(` \(elapsed \d+s\)$`)
	var got []string
	for _, l := range lines(stdout) {
		if strings.HasPrefix(l, "PASS ") || strings.HasPrefix(l, "FAIL ") || strings.HasPrefix(l, "SLICE ") {
			if strings.HasPrefix(l, "SLICE ") && !elapsed.MatchString(l) {
				t.Errorf("no elapsed time in %q", l)
			}
			got = append(got, elapsed.ReplaceAllString(l, ""))
		}
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("result lines:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// wantCanaryStep checks that the canary step ran once: the logs of both
// workloads were asked for and the scanner got the clone and both logs.
func (h *harness) wantCanaryStep() {
	h.t.Helper()
	logs := 0
	for _, c := range h.calls(h.kubectlCalls) {
		if strings.Contains(c, " logs ") {
			logs++
		}
	}
	if logs != 2 {
		h.t.Errorf("kubectl logs calls: %d, want 2 (console and proxy)", logs)
	}
	sc := h.calls(h.scannerCalls)
	if len(sc) != 1 {
		h.t.Fatalf("scanner calls: %q, want one", sc)
	}
	if ok, _ := regexp.MatchString(`^-repo \S+/gitops\.git \S+/console\.log \S+/proxy\.log$`, sc[0]); !ok {
		h.t.Errorf("scanner arguments: %q", sc[0])
	}
}

// wantContextOnEveryCall checks that every kubectl call names the context of
// the run and that none changes the current context.
func (h *harness) wantContextOnEveryCall(wantCalls int) {
	h.t.Helper()
	calls := h.calls(h.kubectlCalls)
	if len(calls) != wantCalls {
		h.t.Errorf("kubectl calls: %d, want %d:\n%s", len(calls), wantCalls, strings.Join(calls, "\n"))
	}
	for _, c := range calls {
		if !strings.HasPrefix(c, "--context "+testContext+" ") {
			h.t.Errorf("kubectl call without --context %s: %q", testContext, c)
		}
		if strings.Contains(c, "use-context") {
			h.t.Errorf("kubectl call changes the current context: %q", c)
		}
	}
}

func TestPassingSlice(t *testing.T) {
	h := newHarness(t)
	stdout, stderr, status := h.smoke()
	if status != 0 {
		t.Errorf("exit status %d, want 0\n%s", status, stderr)
	}
	wantLines(t, stdout, "PASS 10-first", "PASS 20-second", "PASS canary check", "SLICE 1 PASS")
	h.wantCanaryStep()
	// One call per check and the two logs calls.
	h.wantContextOnEveryCall(4)
	want := []string{
		"--context " + testContext + " get namespace first",
		"--context " + testContext + " get namespace second",
		"--context " + testContext + " -n ns-of-the-test logs deployment/console-of-the-test --all-pods=true --all-containers=true --tail=-1",
		"--context " + testContext + " -n ns-of-the-test logs deployment/proxy-of-the-test --all-pods=true --all-containers=true --tail=-1",
	}
	if got := h.calls(h.kubectlCalls); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("kubectl calls:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestFailingCheck(t *testing.T) {
	h := newHarness(t)
	h.env["SLICE"] = "2"
	stdout, _, status := h.smoke()
	if status != 1 {
		t.Errorf("exit status %d, want 1", status)
	}
	// The checks after the failing one run, and so does the canary step.
	// 40 and 50: a failing command in the middle of a check, and at the start of
	// a pipe, fails the check (the runner runs it with bash -euo pipefail).
	wantLines(t, stdout, "PASS 10-ok", "FAIL 20-bad (exit 1)", "PASS 30-after",
		"FAIL 40-false-mid-file (exit 1)", "FAIL 50-false-in-pipe (exit 1)", "PASS canary check", "SLICE 2 FAIL")
	if strings.Contains(stdout, "not reached") {
		t.Errorf("a check went on after a failing command:\n%s", stdout)
	}
	if !strings.Contains(stdout, "want 3 replicas, got 1") {
		t.Errorf("the output of the failing check is not shown:\n%s", stdout)
	}
	h.wantCanaryStep()
	h.wantContextOnEveryCall(5)
}

func TestBoundedWaitRunsOut(t *testing.T) {
	h := newHarness(t)
	h.env["SLICE"] = "3"
	stdout, stderr, status := h.smoke()
	if status != 1 {
		t.Errorf("exit status %d, want 1", status)
	}
	wantLines(t, stdout, "FAIL 10-wait-runs-out (exit 1)", "PASS canary check", "SLICE 3 FAIL")
	if !strings.Contains(stderr, "wait_until: not true after 1s: k get pod never-there") {
		t.Errorf("no message of the bounded wait on standard error:\n%s", stderr)
	}
	h.wantCanaryStep()
	// The wait polled more than once, every time with the context.
	polls := 0
	for _, c := range h.calls(h.kubectlCalls) {
		if strings.HasSuffix(c, " get pod never-there") {
			polls++
		}
	}
	if polls < 2 {
		t.Errorf("the bounded wait polled %d times, want at least 2", polls)
	}
	h.wantContextOnEveryCall(polls + 2)
}

func TestCanaryFoundFailsAPassingSlice(t *testing.T) {
	h := newHarness(t)
	h.env["SCANNER_STATUS"] = "1"
	stdout, _, status := h.smoke()
	if status != 1 {
		t.Errorf("exit status %d, want 1", status)
	}
	wantLines(t, stdout, "PASS 10-first", "PASS 20-second",
		"FAIL canary check (canary found, see the lines above)", "SLICE 1 FAIL")
	h.wantCanaryStep()
}

func TestScannerErrorFails(t *testing.T) {
	h := newHarness(t)
	h.env["SCANNER_STATUS"] = "2"
	stdout, _, status := h.smoke()
	if status != 1 {
		t.Errorf("exit status %d, want 1", status)
	}
	wantLines(t, stdout, "PASS 10-first", "PASS 20-second",
		"FAIL canary check (scanner error, status 2: the scan is not complete)", "SLICE 1 FAIL")
}

func TestCorpusNotAvailableFails(t *testing.T) {
	t.Run("logs", func(t *testing.T) {
		h := newHarness(t)
		h.env["KUBECTL_LOGS_FAIL"] = "1"
		stdout, _, status := h.smoke()
		if status != 1 {
			t.Errorf("exit status %d, want 1", status)
		}
		wantLines(t, stdout, "PASS 10-first", "PASS 20-second",
			"FAIL canary check (could not get the logs of deployment/console-of-the-test in ns-of-the-test)", "SLICE 1 FAIL")
		if sc := h.calls(h.scannerCalls); len(sc) != 0 {
			t.Errorf("the scanner ran on a corpus that is not complete: %q", sc)
		}
	})
	t.Run("clone", func(t *testing.T) {
		h := newHarness(t)
		h.env["GITOPS_REPO"] = filepath.Join(h.dir, "no-such-repo")
		stdout, _, status := h.smoke()
		if status != 1 {
			t.Errorf("exit status %d, want 1", status)
		}
		wantLines(t, stdout, "PASS 10-first", "PASS 20-second",
			"FAIL canary check (could not clone the GitOps repo)", "SLICE 1 FAIL")
	})
}

// TestNothingToScanFails: a canary check that scanned nothing must not pass.
func TestNothingToScanFails(t *testing.T) {
	t.Run("repo without commits", func(t *testing.T) {
		h := newHarness(t)
		empty := filepath.Join(h.dir, "empty-repo")
		gitInit(t, empty)
		h.env["GITOPS_REPO"] = empty
		stdout, _, status := h.smoke()
		if status != 1 {
			t.Errorf("exit status %d, want 1", status)
		}
		wantLines(t, stdout, "PASS 10-first", "PASS 20-second",
			"FAIL canary check (the GitOps repo has no commits: nothing to scan)", "SLICE 1 FAIL")
		if sc := h.calls(h.scannerCalls); len(sc) != 0 {
			t.Errorf("the scanner ran: %q", sc)
		}
	})
	t.Run("empty logs", func(t *testing.T) {
		h := newHarness(t)
		delete(h.env, "SLICE")
		emptyLog := filepath.Join(h.dir, "empty.log")
		writeFile(t, emptyLog, "", 0o600)
		h.env["KUBECTL_LOG_FILE"] = emptyLog
		stdout, _, status := h.canary()
		if status != 1 {
			t.Errorf("exit status %d, want 1", status)
		}
		wantLines(t, stdout,
			"FAIL canary check (the logs of deployment/console-of-the-test in ns-of-the-test are empty: nothing to scan)")
		if sc := h.calls(h.scannerCalls); len(sc) != 0 {
			t.Errorf("the scanner ran: %q", sc)
		}
	})
	t.Run("real scanner, repo without commits", func(t *testing.T) {
		h := newHarness(t)
		delete(h.env, "SLICE")
		delete(h.env, "SMOKE_CANARY_BIN")
		empty := filepath.Join(h.dir, "empty-repo")
		gitInit(t, empty)
		h.env["GITOPS_REPO"] = empty
		stdout, _, status := h.canary()
		if status != 1 {
			t.Errorf("exit status %d, want 1", status)
		}
		wantLines(t, stdout, "FAIL canary check (the GitOps repo has no commits: nothing to scan)")
	})
}

func TestCanaryAlone(t *testing.T) {
	for _, tc := range []struct {
		name, scannerStatus, line string
		status                    int
	}{
		{"clean", "0", "PASS canary check", 0},
		{"found", "1", "FAIL canary check (canary found, see the lines above)", 1},
		{"error", "2", "FAIL canary check (scanner error, status 2: the scan is not complete)", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			delete(h.env, "SLICE")
			h.env["SCANNER_STATUS"] = tc.scannerStatus
			stdout, _, status := h.canary()
			if status != tc.status {
				t.Errorf("exit status %d, want %d", status, tc.status)
			}
			wantLines(t, stdout, tc.line)
			h.wantCanaryStep()
			h.wantContextOnEveryCall(2)
		})
	}
}

// TestRefusals: nothing runs (no kubectl call, no scanner call) when an input
// is missing or wrong or the slice has no checks.
func TestRefusals(t *testing.T) {
	for _, tc := range []struct {
		name    string
		change  func(env map[string]string)
		message string
	}{
		{"SLICE missing", func(e map[string]string) { delete(e, "SLICE") }, "error: SLICE is required"},
		{"SLICE empty", func(e map[string]string) { e["SLICE"] = "" }, "error: SLICE is required"},
		{"SLICE 5", func(e map[string]string) { e["SLICE"] = "5" }, "error: SLICE must be 1, 2, 3 or 4: got 5"},
		{"CONTEXT missing", func(e map[string]string) { delete(e, "CONTEXT") }, "error: CONTEXT is required"},
		{"foreign context", func(e map[string]string) { e["CONTEXT"] = "kind-other-repo-dev" },
			"error: CONTEXT must be kind-agent-dev-console-<name>, a cluster of this repo (AGENTS.md host rules): refusing kind-other-repo-dev"},
		{"context without a name", func(e map[string]string) { e["CONTEXT"] = "kind-agent-dev-console-" },
			"error: CONTEXT must be kind-agent-dev-console-<name>"},
		{"GITOPS_REPO missing", func(e map[string]string) { delete(e, "GITOPS_REPO") }, "error: GITOPS_REPO is required"},
		{"NAMESPACE missing", func(e map[string]string) { delete(e, "NAMESPACE") }, "error: NAMESPACE is required"},
		{"CONSOLE missing", func(e map[string]string) { delete(e, "CONSOLE") }, "error: CONSOLE is required"},
		{"PROXY missing", func(e map[string]string) { delete(e, "PROXY") }, "error: PROXY is required"},
		{"LOGS missing", func(e map[string]string) { delete(e, "LOGS") }, "error: LOGS is required"},
		{"LOGS loki", func(e map[string]string) { e["LOGS"] = "loki" }, "error: LOGS must be kubectl"},
		{"slice without checks", func(e map[string]string) { e["SLICE"] = "4" }, "error: slice 4 has no checks"},
		{"slice directory missing", func(e map[string]string) { e["SMOKE_DIR"] = filepath.Join(e["SMOKE_DIR"], "s4") },
			"error: slice 1 has no checks"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			tc.change(h.env)
			stdout, stderr, status := h.smoke()
			if status != 2 {
				t.Errorf("exit status %d, want 2", status)
			}
			if !strings.Contains(stderr, tc.message) {
				t.Errorf("standard error:\n%s\nwant it to contain %q", stderr, tc.message)
			}
			if strings.Contains(stdout, "PASS") {
				t.Errorf("a refusal printed PASS:\n%s", stdout)
			}
			if c := h.calls(h.kubectlCalls); len(c) != 0 {
				t.Errorf("kubectl was called: %q", c)
			}
			if c := h.calls(h.scannerCalls); len(c) != 0 {
				t.Errorf("the scanner was called: %q", c)
			}
		})
	}
}

func TestUserPartInRepoURLRefusedAndNotPrinted(t *testing.T) {
	for _, url := range []string{
		"https://someone:not-a-real-token@git.invalid/owner/repo.git",
		"https://not-a-real-token@git.invalid/owner/repo.git",
		"https://someone:@git.invalid/owner/repo.git",
		"ssh://not-a-real-token@git.invalid/owner/repo.git",
	} {
		h := newHarness(t)
		h.env["GITOPS_REPO"] = url
		stdout, stderr, status := h.smoke()
		if status != 2 {
			t.Errorf("%s: exit status %d, want 2", url, status)
		}
		if !strings.Contains(stderr, "error: GITOPS_REPO must not hold a user or credential before the host") {
			t.Errorf("%s: standard error:\n%s", url, stderr)
		}
		if strings.Contains(stdout+stderr, "not-a-real-token") || strings.Contains(stdout+stderr, "someone") {
			t.Errorf("%s: the user part of the URL was printed", url)
		}
		if c := h.calls(h.kubectlCalls); len(c) != 0 {
			t.Errorf("%s: kubectl was called: %q", url, c)
		}
	}
}

// An @ after the host part is not a user part.
func TestAtSignInRepoPathAccepted(t *testing.T) {
	h := newHarness(t)
	repo := filepath.Join(h.dir, "at@sign")
	gitInit(t, repo)
	git(t, repo, "-c", "user.name=self-test", "-c", "user.email=self-test@noreply.invalid",
		"commit", "--quiet", "--allow-empty", "-m", "a commit")
	h.env["GITOPS_REPO"] = "file://" + repo
	stdout, stderr, status := h.smoke()
	if status != 0 {
		t.Errorf("exit status %d, want 0:\n%s", status, stderr)
	}
	wantLines(t, stdout, "PASS 10-first", "PASS 20-second", "PASS canary check", "SLICE 1 PASS")
}

// TestMakeTargets: the commands of the bead, through test/Makefile.
func TestMakeTargets(t *testing.T) {
	makeArgs := func(target string, env map[string]string, without ...string) []string {
		args := []string{"--no-print-directory", "-C", "..", target}
		for _, name := range []string{"SLICE", "CONTEXT", "GITOPS_REPO", "NAMESPACE", "CONSOLE", "PROXY", "LOGS"} {
			if v, ok := env[name]; ok && !contains(without, name) {
				args = append(args, name+"="+v)
			}
		}
		return args
	}
	// The inputs go on the make command line, not through the environment.
	inputs := func(h *harness) map[string]string {
		in := map[string]string{}
		for _, name := range []string{"SLICE", "CONTEXT", "GITOPS_REPO", "NAMESPACE", "CONSOLE", "PROXY", "LOGS"} {
			in[name] = h.env[name]
			delete(h.env, name)
		}
		return in
	}

	t.Run("smoke", func(t *testing.T) {
		h := newHarness(t)
		stdout, stderr, status := h.run("make", makeArgs("smoke", inputs(h))...)
		if status != 0 {
			t.Errorf("exit status %d, want 0\n%s", status, stderr)
		}
		wantLines(t, stdout, "PASS 10-first", "PASS 20-second", "PASS canary check", "SLICE 1 PASS")
		h.wantContextOnEveryCall(4)
	})
	t.Run("canary", func(t *testing.T) {
		h := newHarness(t)
		stdout, stderr, status := h.run("make", makeArgs("canary", inputs(h), "SLICE")...)
		if status != 0 {
			t.Errorf("exit status %d, want 0\n%s", status, stderr)
		}
		wantLines(t, stdout, "PASS canary check")
		h.wantCanaryStep()
	})
	for _, tc := range []struct {
		name    string
		without string
		context string
		message string
	}{
		{"SLICE missing", "SLICE", testContext, "error: SLICE is required"},
		{"CONTEXT missing", "CONTEXT", "", "error: CONTEXT is required"},
		{"foreign context", "", "kind-other-repo-dev", "error: CONTEXT must be kind-agent-dev-console-<name>"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			in := inputs(h)
			in["CONTEXT"] = tc.context
			_, stderr, status := h.run("make", makeArgs("smoke", in, tc.without)...)
			if status == 0 {
				t.Error("exit status 0, want a failure")
			}
			if !strings.Contains(stderr, tc.message) {
				t.Errorf("standard error:\n%s\nwant it to contain %q", stderr, tc.message)
			}
			if c := h.calls(h.kubectlCalls); len(c) != 0 {
				t.Errorf("kubectl was called: %q", c)
			}
		})
	}
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// TestRealScanner runs the canary step with the scanner built from
// test/canary, as a real run does: clean logs pass, a canary in the logs of a
// workload fails the step, and its value is not printed.
func TestRealScanner(t *testing.T) {
	// Put together here so that this file holds no canary.
	value := "CANARY-" + "selftest-" + strings.Repeat("0123456789abcdef", 2)

	t.Run("clean", func(t *testing.T) {
		h := newHarness(t)
		delete(h.env, "SMOKE_CANARY_BIN")
		stdout, stderr, status := h.canary()
		if status != 0 {
			t.Errorf("exit status %d, want 0\n%s", status, stderr)
		}
		wantLines(t, stdout, "PASS canary check")
	})
	t.Run("canary in a log", func(t *testing.T) {
		h := newHarness(t)
		delete(h.env, "SMOKE_CANARY_BIN")
		logFile := filepath.Join(h.dir, "workload.log")
		writeFile(t, logFile, "line one\ntoken="+value+"\n", 0o600)
		h.env["KUBECTL_LOG_FILE"] = logFile
		stdout, stderr, status := h.canary()
		if status != 1 {
			t.Errorf("exit status %d, want 1\n%s", status, stderr)
		}
		wantLines(t, stdout, "FAIL canary check (canary found, see the lines above)")
		if n := strings.Count(stdout, "line=2 encoding=raw canary=selftest "); n != 2 {
			t.Errorf("match lines for the two logs: %d, want 2:\n%s", n, stdout)
		}
		if strings.Contains(stdout+stderr, value) {
			t.Error("the canary value was printed")
		}
	})
}
