// Command rehash reads a hand-written routing table (docs/06 §6.5) on
// standard input, fills in the per-Endpoint and table hashes with
// inbound.SetHashes and writes the table to standard output. Dev tool for the
// spike deployment (README.md next to it); the console generates real tables.
package main

import (
	"fmt"
	"io"
	"os"

	"sigs.k8s.io/yaml"

	"github.com/lago-morph/agent-dev-console/pkg/inbound"
)

func main() {
	if err := run(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "rehash:", err)
		os.Exit(1)
	}
}

func run(in io.Reader, out io.Writer) error {
	b, err := io.ReadAll(in)
	if err != nil {
		return err
	}
	var t inbound.RouteTable
	if err := yaml.UnmarshalStrict(b, &t); err != nil {
		return err
	}
	if err := inbound.SetHashes(&t); err != nil {
		return err
	}
	b, err = yaml.Marshal(t)
	if err != nil {
		return err
	}
	_, err = out.Write(b)
	return err
}
