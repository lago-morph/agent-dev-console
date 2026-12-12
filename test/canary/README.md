# test/canary: canary scanner

Finds canaries `CANARY-<credential-name>-<32 hex>` (`docs/08` §2.3) in raw,
base64 and hex form (`docs/10` §4) in

- a local git repository: every commit reachable from any ref, its commit
  object (message and headers) and every blob of its tree;
- log text, given as files or on standard input.

It only reads what it is given. It does not talk to a cluster or to GitHub:
cloning the GitOps repo and fetching the logs of `adc-console` and the Inbound
Auth Proxy is the job of the smoke harness, which calls this scanner last.

## Run

From the repository root (needs `go` and `git` on `PATH`):

```sh
go run ./test/canary -repo <dir>                       # a git repository
go run ./test/canary <log file>...                     # log files
kubectl ... logs ... | go run ./test/canary -          # log text on standard input
go run ./test/canary -repo <dir> console.log proxy.log # both
```

`<dir>` is a local clone. Only what the clone holds is scanned, so clone all
refs that matter.

## Output and exit status

One line per match on standard output:

```
git commit=<commit id> path="<path>" encoding=<raw|base64|hex> canary=<name> sha256=<8 hex>
git commit=<commit id> message encoding=<raw|base64|hex> canary=<name> sha256=<8 hex>
log source="<file or stdin>" line=<n> encoding=<raw|base64|hex> canary=<name> sha256=<8 hex>
```

The canary value is never printed: `canary` is its credential name and
`sha256` the first 8 hex characters of the SHA-256 of the whole canary.

A blob is scanned once and reported with the oldest commit, and the path
there, that hold it.

| Exit status | Meaning |
|---|---|
| 0 | clean: no match |
| 1 | at least one match |
| 2 | error (bad arguments, not a git repository, unreadable file); the scan is not complete |

`go run` itself exits 1 for every non-zero status of the program (it prints
`exit status 2` for an error). To get the statuses above, build the binary
first: `go build -o <file> ./test/canary`.

## What it finds

- Raw: the canary text itself.
- Base64 (standard alphabet) and hex (either case): the canary inside any
  encoded text, at any offset, as long as the encoded text is unbroken (one run
  of alphabet characters, no line breaks inside it).

Nothing else is scanned for: no base64url or URL-encoded form, no real API key
or token, no value filled by Generate (see bead adc-tiy.2 for the open
question).

## Self-test

`canary_test.go` builds a temporary git repository and log files, plants a
fresh canary in each encoding in a blob of the current tree, a blob that exists
only in an earlier commit, a commit message and a log line, and checks that each
is found and named, that a clean repository and clean logs give exit 0, and that
the value is never in the output. It runs with `make test`:

```sh
go test ./test/canary
```
