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
	return r.gitInput("", args...)
}

// gitInput runs git with the given standard input and returns its output.
func (r *gitRepo) gitInput(stdin string, args ...string) string {
	r.t.Helper()
	cmd := exec.Command("git", append([]string{"-C", r.dir}, args...)...)
	cmd.Stdin = strings.NewReader(stdin)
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
	want := fmt.Sprintf("%s encoding=%s canary=%s sha256=%s\n", where, encoding, canaryName, shortHash(canary))
	if output != want {
		// output is not printed: on a failure it may hold the value.
		t.Errorf("output is not the one expected line %q (got %d lines)", want, strings.Count(output, "\n"))
	}
	wantNoValue(t, output, canary, planted)
}

// wantNoValue checks that the output holds none of the canaries, none of
// their 32 hex characters and none of the other given texts.
func wantNoValue(t *testing.T, output string, secrets ...string) {
	t.Helper()
	for _, secret := range secrets {
		if strings.Contains(output, secret) {
			t.Errorf("the output contains a canary value")
		}
		if strings.HasPrefix(secret, canaryPrefix) && strings.Contains(output, secret[len(secret)-canaryHexLen:]) {
			t.Errorf("the output contains the 32 hex characters of a canary")
		}
	}
}

func shortHash(canary string) string {
	sum := sha256.Sum256([]byte(canary))
	return hex.EncodeToString(sum[:4])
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

// TestAdjacentCanaries checks that canaries joined by a name character are
// reported one by one and that no 32 hex characters reach the output.
func TestAdjacentCanaries(t *testing.T) {
	first, second := newCanary(t), newCanary(t)
	otherHex := second[len(second)-canaryHexLen:]
	for _, tc := range []struct {
		name, text string
		canaries   []string
	}{
		{"joined_by_hyphen", first + "-" + second, []string{first, second}},
		{"joined_by_underscore", first + "_" + second, []string{first, second}},
		{"followed_by_hyphen_and_32_hex", first + "-" + otherHex, []string{first}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, output := scanOutput(t, "msg="+tc.text+"\n", "-")
			if code != exitFound {
				t.Errorf("exit status = %d, want %d", code, exitFound)
			}
			want := ""
			for _, c := range tc.canaries {
				want += fmt.Sprintf("log source=\"stdin\" line=1 encoding=raw canary=%s sha256=%s\n", canaryName, shortHash(c))
			}
			if output != want {
				t.Errorf("output is not the %d expected lines (got %d lines)", len(tc.canaries), strings.Count(output, "\n"))
			}
			wantNoValue(t, output, first, second, otherHex)
		})
	}
}

// TestReachableFromTag checks objects that a ref reaches without a commit:
// a blob and a tree that a tag points at, and the message of an annotated tag.
func TestReachableFromTag(t *testing.T) {
	for _, enc := range encodings {
		t.Run("blob_a_tag_points_at/"+enc.name, func(t *testing.T) {
			canary := newCanary(t)
			planted := enc.encode(canary)
			repo := newGitRepo(t)
			repo.commit("workers/worker-a.yaml", cleanManifest, "add worker-a")
			blob := repo.gitInput("value: "+planted+"\n", "hash-object", "-w", "--stdin")
			repo.git("tag", "kept-blob", blob)

			code, output := scanOutput(t, "", "-repo", repo.dir)
			wantOneMatch(t, code, output, fmt.Sprintf("git object=%s path=%q", blob, ""), enc.name, canary, planted)
		})

		t.Run("tree_a_tag_points_at/"+enc.name, func(t *testing.T) {
			canary := newCanary(t)
			planted := enc.encode(canary)
			repo := newGitRepo(t)
			repo.commit("workers/worker-a.yaml", cleanManifest, "add worker-a")
			blob := repo.gitInput("value: "+planted+"\n", "hash-object", "-w", "--stdin")
			tree := repo.gitInput("100644 blob "+blob+"\tep-bearer.yaml\n", "mktree")
			repo.git("tag", "kept-tree", tree)

			code, output := scanOutput(t, "", "-repo", repo.dir)
			wantOneMatch(t, code, output, fmt.Sprintf("git object=%s path=%q", blob, "ep-bearer.yaml"), enc.name, canary, planted)
		})

		t.Run("annotated_tag_message/"+enc.name, func(t *testing.T) {
			canary := newCanary(t)
			planted := enc.encode(canary)
			repo := newGitRepo(t)
			repo.commit("workers/worker-a.yaml", cleanManifest, "add worker-a")
			repo.git("tag", "--annotate", "v1", "--message", "value "+planted+" set")
			tag := repo.git("rev-parse", "refs/tags/v1")

			code, output := scanOutput(t, "", "-repo", repo.dir)
			wantOneMatch(t, code, output, fmt.Sprintf("git tag=%s message", tag), enc.name, canary, planted)
		})
	}
}

// TestFileName checks that a canary in a file name is found, and that a path
// with a canary in it is never printed as it is.
func TestFileName(t *testing.T) {
	for _, enc := range encodings {
		if enc.name == "base64" {
			continue // base64 text can hold a slash, which no file name can
		}
		t.Run("clean_content/"+enc.name, func(t *testing.T) {
			canary := newCanary(t)
			planted := enc.encode(canary)
			repo := newGitRepo(t)
			repo.commit("workers/worker-a.yaml", cleanManifest, "add worker-a")
			commit := repo.commit("credentials/"+planted, "data: {}\n", "add credential")

			code, output := scanOutput(t, "", "-repo", repo.dir)
			wantOneMatch(t, code, output, fmt.Sprintf("git commit=%s tree=%q filename", commit, "credentials"), enc.name, canary, planted)
		})
	}

	t.Run("canary_in_content_too", func(t *testing.T) {
		inName, inContent := newCanary(t), newCanary(t)
		repo := newGitRepo(t)
		commit := repo.commit(inName+"/"+hex.EncodeToString([]byte(inName)), "value: "+inContent+"\n", "add credential")

		code, output := scanOutput(t, "", "-repo", repo.dir)
		if code != exitFound {
			t.Errorf("exit status = %d, want %d", code, exitFound)
		}
		redacted := fmt.Sprintf("CANARY-%s-<sha256=%s>", canaryName, shortHash(inName))
		for _, want := range []string{
			fmt.Sprintf("git commit=%s tree=%q filename encoding=raw canary=%s sha256=%s\n", commit, "", canaryName, shortHash(inName)),
			fmt.Sprintf("git commit=%s tree=%q filename encoding=hex canary=%s sha256=%s\n", commit, redacted, canaryName, shortHash(inName)),
			fmt.Sprintf("git commit=%s path=%q encoding=raw canary=%s sha256=%s\n", commit, "<redacted>", canaryName, shortHash(inContent)),
		} {
			if !strings.Contains(output, want) {
				t.Errorf("the output lacks the line %q", want)
			}
		}
		if n := strings.Count(output, "\n"); n != 3 {
			t.Errorf("got %d lines, want 3", n)
		}
		wantNoValue(t, output, inName, inContent, hex.EncodeToString([]byte(inName)))
	})
}

// TestReplaceRef checks that refs/replace cannot hide a blob.
func TestReplaceRef(t *testing.T) {
	canary := newCanary(t)
	repo := newGitRepo(t)
	commit := repo.commit("credentials/ep-bearer.yaml", "value: "+canary+"\n", "add credential")
	blob := repo.git("rev-parse", "HEAD:credentials/ep-bearer.yaml")
	clean := repo.gitInput("value: none\n", "hash-object", "-w", "--stdin")
	repo.git("replace", blob, clean)

	code, output := scanOutput(t, "", "-repo", repo.dir)
	wantOneMatch(t, code, output, fmt.Sprintf("git commit=%s path=%q", commit, "credentials/ep-bearer.yaml"), "raw", canary, canary)
}

// TestRepoIsTheOneNamed checks that -repo decides what is scanned: not git
// variables of the caller, and not a repository above the directory.
func TestRepoIsTheOneNamed(t *testing.T) {
	canary := newCanary(t)
	repo := newGitRepo(t)
	commit := repo.commit("credentials/ep-bearer.yaml", "value: "+canary+"\n", "add credential")
	clean := newGitRepo(t)
	clean.commit("workers/worker-a.yaml", cleanManifest, "add worker-a")

	t.Run("not_a_repository_inside_one", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{"-repo", filepath.Join(repo.dir, "credentials")}, strings.NewReader(""), &stdout, &stderr)
		if code != exitError || stdout.Len() != 0 || stderr.Len() == 0 {
			t.Errorf("exit status = %d with %d bytes of output, want %d, no output and an error message", code, stdout.Len(), exitError)
		}
	})

	t.Run("git_variables_of_the_caller", func(t *testing.T) {
		t.Setenv("GIT_DIR", filepath.Join(clean.dir, ".git"))
		t.Setenv("GIT_WORK_TREE", clean.dir)
		code, output := scanOutput(t, "", "-repo", repo.dir)
		wantOneMatch(t, code, output, fmt.Sprintf("git commit=%s path=%q", commit, "credentials/ep-bearer.yaml"), "raw", canary, canary)
	})
}

// TestEmptyRepo checks that a repository without a ref is clean, with a
// warning that nothing was scanned.
func TestEmptyRepo(t *testing.T) {
	repo := newGitRepo(t)
	var stdout, stderr bytes.Buffer
	code := run([]string{"-repo", repo.dir}, strings.NewReader(""), &stdout, &stderr)
	if code != exitClean || stdout.Len() != 0 {
		t.Errorf("exit status = %d with %d bytes of output, want %d and none", code, stdout.Len(), exitClean)
	}
	if !strings.Contains(stderr.String(), "nothing was scanned") {
		t.Errorf("no warning that nothing was scanned: %q", stderr.String())
	}
}
