# stub-llm

Deterministic **Anthropic Messages API** endpoint (08 §3.3). Model base URL:
`https://stub-llm.adc-stubs.svc:8443` (a Model's `baseUrl` must be `https://`, FR-205; certificate
`stub-llm-tls` from ClusterIssuer `adc-private-ca`, served once the Secret is mounted). For a Model
that a Runtime Agent uses, write the full name `https://stub-llm.adc-stubs.svc.cluster.local:8443`:
the agent sandbox resolves only fully qualified names, and reaches the stub because Substrate's
egress proxy trusts `adc-private-ca` (`platform/gateway`, bead adc-2zg.1). The same API
over plain HTTP: `http://stub-llm.adc-stubs.svc:8080`. Admin: 9090.

* `POST /v1/messages` (also `/anthropic/v1/messages`): `stream: false` → one `message` object;
  `stream: true` → SSE (`message_start`, `content_block_start`, `ping`, `content_block_delta`…,
  `content_block_stop`, `message_delta`, `message_stop`), chunked and flushed per event.
* `GET /v1/models` → one model `stub-model`. `/openai/...` → 501 (OpenAI mode is post-MVP, `00` §21.8).
* API key from `x-api-key` or `Authorization: Bearer`. Accepted keys: one per file in
  `/etc/stub-llm/keys` (optional Secret `stub-llm-keys`, e.g. keys `stub-inference`, `ext-creds`
  holding the canaries). Without that Secret any non-empty key is accepted ("open" mode); a wrong
  or missing key gets 401 `authentication_error`. Keys are recorded only as hashes.

  ```
  kubectl -n adc-stubs create secret generic stub-llm-keys --from-file=stub-inference=<file> \
    --dry-run=client -o yaml | kubectl -n adc-stubs apply -f -    # picked up per request
  ```

## Scripts (`#script:` lines in the newest user message that has one)

One directive gives the answer: the last line that is not `#script:delay`. Every `#script:delay`
line of that message adds a wait before it (`#script:delay 30` followed by `#script:echo-input`
waits 30 s, then answers the input), on each request of the call.

| Directive | Answer |
|---|---|
| (none) | `stub-llm: ok` |
| `#script:answer <text>` | `<text>` |
| `#script:echo-system` | effective system prompt (string, or text blocks joined by `\n\n`) |
| `#script:echo-input` | full text of the last user message |
| `#script:echo-tools` | offered tool names, comma-separated |
| `#script:http <METHOD> <connection> <path> [Header=value…]` | turn 1: `tool_use` of the shell tool with `curl -s -o /dev/null -w '%{http_code}' -X <METHOD> [-H …] <base><path>` (`<base>` = `<connection>` if it contains `://`, else `http://<connection>`); turn 2 (last user message has a `tool_result`): the tool output (= status code) |
| `#script:git <clone\|fetch\|push> <gitrepository> [branch]` | as above with the clone instructions of the system prompt's section `## Git repository <gitrepository> (system-generated)` (`06` §5.2, run as written: header, URL and directory are the console's); `fetch` then runs `git -C <dir> fetch origin <branch>` (if given), `push` runs `git -C <dir> push origin HEAD:refs/heads/<branch>` (branch required, no new commit, SP-21 g6); then `echo "exit=<rc> head=<sha>"`. No such section: the answer says so |
| `#script:sh <command>` | as above with `sh -c '<command>'; echo "exit=<rc>"` |
| `#script:delay <s>` | alone: waits, then `delayed <s>s`; with another directive: waits, then that directive's answer |
| `#script:stream <n> <ms>` | `tok0 … tok<n-1>`, streamed as n deltas `<ms>` apart (non-streaming: waits n·ms) |
| `#script:fail` | HTTP 500 `api_error` |

Shell tool: the first offered tool whose name matches `SHELL_TOOL_REGEX`
(`shell|bash|exec|command|run|terminal`) or exactly `SHELL_TOOL`; its argument is `SHELL_TOOL_ARG`,
else the first required string property, else `command`. kagent 1.1.0-beta1 offers `read_file,
write_file, edit_file, list_files, grep_file, bash, ask_user`; the shell tool is `bash` with the
argument `command`, which the defaults pick (SP-21, `test/spikes/sp-21/RESULTS.md`;
`images/harness/README.md`).

What the address of `#script:http` and `#script:git` looks like (owner decision A6, `docs/00`
§25; `docs/06` §2.3, §3.5; SP-A6, `test/spikes/sp-a6/RESULTS.md`):

* A Connection's agent-facing base URL is
  `http://adc-egress-<connection>.<console-ns>.svc.cluster.local:8080/<origin>`, a GitRepository's
  clone URL `http://adc-egress-<gitrepository>.<console-ns>.svc.cluster.local:8080/git<path of url>`
  (as `pkg/prompt` renders them). No gateway token: the agent sends no extra header.
* So a probe is written with the base URL the console shows:
  `#script:http GET http://adc-egress-echo-a-items.<console-ns>.svc.cluster.local:8080/<origin> /items/42`.
  The stub does not resolve a Connection name.
* `#script:git` runs the generated instructions, so the clone URL, the directory and the git identity
  are whatever the console rendered (bead adc-tiy.5). Clone and push can be two turns of one
  context or one: push runs the clone instructions first (they fetch when the clone exists).
* `#script:sh` takes one line; the command is one quoted shell word
  (`#script:sh 'curl -s -H "X: y" <url> | jq .id'`), quotes outside it are removed. A multi-line
  script is sent base64-encoded.

## Records

Stubkit record (full body up to 1 MiB) plus `llm`: `auth` (`ok`/`open`/`rejected`), `model`,
`stream`, `members` (top-level JSON keys, sorted — presence of `temperature`, `top_k`, …),
`system`, `last_user_text`, `directive`, `tools`, `tool_results`, `answer`, `tool_call`.
`traceparent` is in `headers`; source address in `source`.
