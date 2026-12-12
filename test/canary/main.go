// Command canary scans a local git repository and log text for canaries
// CANARY-<name>-<32 hex> in raw, base64 and hex form (docs/10 §4). See
// README.md.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
)

const (
	exitClean = 0
	exitFound = 1
	exitError = 2
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("canary", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		_, _ = fmt.Fprint(stderr, "usage: canary [-repo <dir>] [<log file> | -]...\n"+
			"  -repo <dir>  local git repository: every object reachable from any ref\n"+
			"  <log file>   log text; - reads standard input\n"+
			"exit status: 0 clean, 1 canary found, 2 error\n")
	}
	repo := fs.String("repo", "", "")
	if err := fs.Parse(args); err != nil {
		return exitError
	}
	if *repo == "" && fs.NArg() == 0 {
		fs.Usage()
		return exitError
	}

	matches := 0
	if *repo != "" {
		n, objects, err := scanRepo(*repo, stdout)
		matches += n
		if err != nil {
			_, _ = fmt.Fprintln(stderr, "canary:", err)
			return exitError
		}
		if objects == 0 {
			_, _ = fmt.Fprintf(stderr, "canary: warning: %s has no ref with an object: nothing was scanned there\n", *repo)
		}
	}
	for _, name := range fs.Args() {
		n, err := scanLogFile(name, stdin, stdout)
		matches += n
		if err != nil {
			_, _ = fmt.Fprintln(stderr, "canary:", err)
			return exitError
		}
	}
	if matches > 0 {
		return exitFound
	}
	return exitClean
}

func scanLogFile(name string, stdin io.Reader, stdout io.Writer) (int, error) {
	if name == "-" {
		return scanLog("stdin", stdin, stdout)
	}
	f, err := os.Open(name)
	if err != nil {
		return 0, err
	}
	defer func() { _ = f.Close() }()
	return scanLog(name, f, stdout)
}
