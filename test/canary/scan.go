package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"regexp"
)

// A canary is CANARY-<credential-name>-<32 hex chars> (docs/08 §2.3).
const (
	canaryPrefix = "CANARY-"
	canaryHexLen = 32
	// The shortest canary has a one-character name.
	minCanaryLen = len(canaryPrefix) + 1 + 1 + canaryHexLen
)

var (
	// The name is matched as short as possible, so a match ends at the first
	// 32 hex characters after a hyphen and the name never holds them: two
	// canaries joined by a name character are two matches.
	rawRE = regexp.MustCompile(`CANARY-[A-Za-z0-9._-]+?-[0-9a-fA-F]{32}`)
	hex32 = regexp.MustCompile(`[0-9a-fA-F]{32}`)
	// A run can only hold a whole canary when it is at least as long as the
	// encoding of the shortest one.
	base64RE = regexp.MustCompile(fmt.Sprintf(`[A-Za-z0-9+/]{%d,}`, (minCanaryLen*8+5)/6))
	hexRE    = regexp.MustCompile(fmt.Sprintf(`[0-9a-fA-F]{%d,}`, minCanaryLen*2))
)

// finding is one canary found in one encoding. It never holds the value.
type finding struct {
	encoding string // raw, base64 or hex
	name     string // the <credential-name> part
	hash     string // first 8 hex chars of the SHA-256 of the canary
}

func (f finding) String() string {
	return fmt.Sprintf("encoding=%s canary=%s sha256=%s", f.encoding, f.name, f.hash)
}

// newFinding describes one raw canary without keeping its value.
func newFinding(encoding string, canary []byte) finding {
	sum := sha256.Sum256(canary)
	name := string(canary[len(canaryPrefix) : len(canary)-canaryHexLen-1])
	if hex32.MatchString(name) {
		// Never print 32 hex characters, whatever they belong to.
		name = "<redacted>"
	}
	return finding{encoding: encoding, name: name, hash: hex.EncodeToString(sum[:4])}
}

// redact makes a path or file name safe to print: a raw canary in it is
// replaced by its name and short hash; text that holds an encoded canary is
// not printed at all.
func redact(s string) string {
	out := rawRE.ReplaceAllStringFunc(s, func(m string) string {
		f := newFinding("raw", []byte(m))
		return canaryPrefix + f.name + "-<sha256=" + f.hash + ">"
	})
	if len(scan([]byte(out))) > 0 {
		return "<redacted>"
	}
	return out
}

// scan returns the canaries in data, each (encoding, canary) pair once.
func scan(data []byte) []finding {
	var out []finding
	seen := map[finding]bool{}
	add := func(encoding string, decoded []byte) {
		for _, m := range rawRE.FindAll(decoded, -1) {
			f := newFinding(encoding, m)
			if !seen[f] {
				seen[f] = true
				out = append(out, f)
			}
		}
	}

	add("raw", data)

	// The encoded text may start anywhere in a run of alphabet characters, so
	// every alignment is tried: 4 for base64, 2 for hex.
	for _, run := range base64RE.FindAll(data, -1) {
		for off := 0; off < 4 && off < len(run); off++ {
			s := run[off:]
			if len(s)%4 == 1 {
				s = s[:len(s)-1]
			}
			dec := make([]byte, base64.RawStdEncoding.DecodedLen(len(s)))
			if n, err := base64.RawStdEncoding.Decode(dec, s); err == nil {
				add("base64", dec[:n])
			}
		}
	}
	for _, run := range hexRE.FindAll(data, -1) {
		for off := 0; off < 2; off++ {
			s := run[off:]
			s = s[:len(s)-len(s)%2]
			dec := make([]byte, hex.DecodedLen(len(s)))
			if n, err := hex.Decode(dec, s); err == nil {
				add("hex", dec[:n])
			}
		}
	}
	return out
}

// scanLog scans log text line by line and writes one line per match to out.
// It returns the number of matches.
func scanLog(source string, r io.Reader, out io.Writer) (int, error) {
	br := bufio.NewReader(r)
	matches := 0
	for line := 1; ; line++ {
		text, err := br.ReadBytes('\n')
		for _, f := range scan(bytes.TrimRight(text, "\r\n")) {
			matches++
			if _, werr := fmt.Fprintf(out, "log source=%q line=%d %s\n", redact(source), line, f); werr != nil {
				return matches, werr
			}
		}
		if err == io.EOF {
			return matches, nil
		}
		if err != nil {
			return matches, fmt.Errorf("read %s: %w", source, err)
		}
	}
}
