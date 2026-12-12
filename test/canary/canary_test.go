package main

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const canaryName = "ep-bearer-token"

// newCanary returns a fresh canary CANARY-<name>-<32 hex> (docs/08 §2.3).
func newCanary(t *testing.T) string {
	t.Helper()
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return "CANARY-" + canaryName + "-" + hex.EncodeToString(b)
}

// The three encodings of docs/10 §4. Each plants the canary inside a longer
// encoded text, as a Secret manifest or a dumped request body would.
var encodings = []struct {
	name   string
	encode func(canary string) string
}{
	{"raw", func(c string) string { return c }},
	{"base64", func(c string) string { return base64.StdEncoding.EncodeToString([]byte("token: " + c + "\n")) }},
	{"hex", func(c string) string { return hex.EncodeToString([]byte("token: " + c + "\n")) }},
}

// gitRepo is a temporary git repository built by the test.
type gitRepo struct {
	t   *testing.T
	dir string
}

func newGitRepo(t *testing.T) *gitRepo {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Fatalf("the self-test needs git on PATH: %v", err)
	}
	r := &gitRepo{t: t, dir: t.TempDir()}
	r.git("init", "--quiet")
	return r
}

func (r *gitRepo) git(args ...string) string {
	r.t.Helper()
	cmd := exec.Command("git", append([]string{"-C", r.dir}, args...)...)
	cmd.Env = append(os.Environ(),
		"GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=canary-test", "GIT_AUTHOR_EMAIL=canary-test@example.invalid",
		"GIT_COMMITTER_NAME=canary-test", "GIT_COMMITTER_EMAIL=canary-test@example.invalid")
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %s: %v", args[0], err)
	}
	return strings.TrimSpace(string(out))
}

// commit writes the file, commits it with the message and returns the commit id.
func (r *gitRepo) commit(path, content, message string) string {
	r.t.Helper()
	full := filepath.Join(r.dir, path)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		r.t.Fatal(err)
	}
	r.git("add", "--all")
	r.git("commit", "--quiet", "--message", message)
	return r.git("rev-parse", "HEAD")
}

const (
	cleanManifest = "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: worker-a\ndata:\n  prompt: hello\n"
	cleanLog      = "level=info msg=\"server started\" addr=:8080\nlevel=info msg=\"commit pushed\" sha=3f2a9c1e\n"
)

// scanOutput runs the scanner and returns its exit status and standard output.
func scanOutput(t *testing.T, stdin string, args ...string) (int, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(args, strings.NewReader(stdin), &stdout, &stderr)
	if stderr.Len() > 0 {
		t.Errorf("unexpected error output: %s", stderr.String())
	}
	return code, stdout.String()
}

// wantOneMatch checks that the scanner reported exactly the line
// "<where> encoding=<encoding> canary=<name> sha256=<short hash>" and that
// the canary value is nowhere in the output.
func wantOneMatch(t *testing.T, code int, output, where, encoding, canary, planted string) {
	t.Helper()
	if code != exitFound {
		t.Errorf("exit status = %d, want %d", code, exitFound)
	}
	sum := sha256.Sum256([]byte(canary))
	want := fmt.Sprintf("%s encoding=%s canary=%s sha256=%s\n", where, encoding, canaryName, hex.EncodeToString(sum[:4]))
	if output != want {
		// output is not printed: on a failure it may hold the value.
		t.Errorf("output is not the one expected line %q (got %d lines)", want, strings.Count(output, "\n"))
	}
	for _, secret := range []string{canary, canary[len(canary)-canaryHexLen:], planted} {
		if strings.Contains(output, secret) {
			t.Errorf("the output contains the canary value")
		}
	}
}

// TestSelfTest plants a fresh canary in each encoding in each of the four
// places and checks that it is found and named.
func TestSelfTest(t *testing.T) {
	for _, enc := range encodings {
		t.Run("blob_in_current_tree/"+enc.name, func(t *testing.T) {
			canary := newCanary(t)
			planted := enc.encode(canary)
			repo := newGitRepo(t)
			repo.commit("workers/worker-a.yaml", cleanManifest, "add worker-a")
			commit := repo.commit("credentials/ep-bearer.yaml", "data:\n  value: "+planted+"\n", "add credential")

			code, output := scanOutput(t, "", "-repo", repo.dir)
			wantOneMatch(t, code, output, fmt.Sprintf("git commit=%s path=%q", commit, "credentials/ep-bearer.yaml"), enc.name, canary, planted)
		})

		t.Run("blob_only_in_earlier_commit/"+enc.name, func(t *testing.T) {
			canary := newCanary(t)
			planted := enc.encode(canary)
			repo := newGitRepo(t)
			repo.commit("workers/worker-a.yaml", cleanManifest, "add worker-a")
			commit := repo.commit("credentials/ep-bearer.yaml", "data:\n  value: "+planted+"\n", "add credential")
			repo.commit("credentials/ep-bearer.yaml", "data: {}\n", "remove the value")

			code, output := scanOutput(t, "", "-repo", repo.dir)
			wantOneMatch(t, code, output, fmt.Sprintf("git commit=%s path=%q", commit, "credentials/ep-bearer.yaml"), enc.name, canary, planted)
		})

		t.Run("commit_message/"+enc.name, func(t *testing.T) {
			canary := newCanary(t)
			planted := enc.encode(canary)
			repo := newGitRepo(t)
			repo.commit("workers/worker-a.yaml", cleanManifest, "add worker-a")
			commit := repo.commit("workers/worker-b.yaml", cleanManifest, "add worker-b\n\nvalue "+planted+" set")

			code, output := scanOutput(t, "", "-repo", repo.dir)
			wantOneMatch(t, code, output, fmt.Sprintf("git commit=%s message", commit), enc.name, canary, planted)
		})

		t.Run("log_line/"+enc.name, func(t *testing.T) {
			canary := newCanary(t)
			planted := enc.encode(canary)
			log := cleanLog + "level=debug msg=\"request\" body=" + planted + "\n" + cleanLog

			file := filepath.Join(t.TempDir(), "adc-console.log")
			if err := os.WriteFile(file, []byte(log), 0o644); err != nil {
				t.Fatal(err)
			}
			code, output := scanOutput(t, "", file)
			wantOneMatch(t, code, output, fmt.Sprintf("log source=%q line=3", file), enc.name, canary, planted)

			code, output = scanOutput(t, log, "-")
			wantOneMatch(t, code, output, `log source="stdin" line=3`, enc.name, canary, planted)
		})
	}
}

// TestClean checks that a repository and logs without a canary give exit 0
// and no output.
func TestClean(t *testing.T) {
	repo := newGitRepo(t)
	repo.commit("workers/worker-a.yaml", cleanManifest, "add worker-a")
	repo.commit("workers/worker-a.yaml", cleanManifest+"  extra: "+strings.Repeat("QUJD", 30)+"\n", "change worker-a")
	repo.commit("notes.txt", "digest "+strings.Repeat("0a1b2c3d", 16)+"\n", "add notes")
	file := filepath.Join(t.TempDir(), "adc-inbound-proxy.log")
	if err := os.WriteFile(file, []byte(cleanLog), 0o644); err != nil {
		t.Fatal(err)
	}

	code, output := scanOutput(t, cleanLog, "-repo", repo.dir, file, "-")
	if code != exitClean {
		t.Errorf("exit status = %d, want %d", code, exitClean)
	}
	if output != "" {
		t.Errorf("output = %q, want none", output)
	}
}

// TestEncodedAtAnyOffset checks that an encoded canary is found wherever it
// starts inside the encoded text and inside a run of alphabet characters.
func TestEncodedAtAnyOffset(t *testing.T) {
	canary := newCanary(t)
	for _, enc := range []struct {
		name   string
		encode func([]byte) string
	}{
		{"base64", base64.StdEncoding.EncodeToString},
		{"hex", hex.EncodeToString},
	} {
		for pad := 0; pad < 3; pad++ {
			for lead := 0; lead < 4; lead++ {
				text := strings.Repeat("A", lead) + enc.encode([]byte(strings.Repeat("x", pad)+canary+"y"))
				got := scan([]byte(text))
				if len(got) != 1 || got[0].encoding != enc.name || got[0].name != canaryName {
					t.Errorf("%s, %d bytes before the canary, %d characters before the text: %d findings", enc.name, pad, lead, len(got))
				}
			}
		}
	}
}
