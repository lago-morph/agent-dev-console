# stub-llm

Deterministic **Anthropic Messages API** endpoint (08 §3.3). Model base URL:
`http://stub-llm.adc-stubs.svc:8080` (Service port 8080; admin 9090).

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
| `#script:git <clone\|fetch\|push> <repo> [branch]` | as above with `git …; echo "exit=<rc> head=<sha>"` in `/tmp/stub-llm-git` |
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

What SP-21 and SP-02 recorded about the address of `#script:http` and `#script:git`:

* A Connection's agent-facing base URL is `<egress gateway base URL>/c/<connection>/<origin>`,
  a GitRepository's clone URL `<egress gateway base URL>/c/<gitrepository>/git<path of url>`
  (`docs/06` §2.3, §3.5). It works only with the full Service name
  (`http://adc-egress.<console-ns>.svc.cluster.local:8080/...`).
* The agent must send the header `X-ADC-Gateway-Token: kagent-credential-injected` (the platform
  replaces the value); without it the gateway answers 401 `authentication failed`.
* So a probe is written with the base URL the console shows and the header:
  `#script:http GET http://adc-egress.<console-ns>.svc.cluster.local:8080/c/echo-a-items/<origin> /items/42 X-ADC-Gateway-Token=kagent-credential-injected`.
  The stub does not resolve a Connection name and does not add the header by itself (asked of
  the owner, adc-tiy.4).
* `#script:git` as built cannot pass the gateway: it sends no `http.extraHeader`, `/tmp` is empty
  again in the next turn (only `/data/workspace` survives, within one context), and
  `git push origin <branch>` fails for a branch that does not exist in the clone (bead adc-tiy.5).
  SP-21 ran git with `#script:sh` and the rendered instructions.
* `#script:sh` takes one line; the command is one quoted shell word
  (`#script:sh 'curl -s -H "X: y" <url> | jq .id'`), quotes outside it are removed. A multi-line
  script is sent base64-encoded.

## Records

Stubkit record (full body up to 1 MiB) plus `llm`: `auth` (`ok`/`open`/`rejected`), `model`,
`stream`, `members` (top-level JSON keys, sorted — presence of `temperature`, `top_k`, …),
`system`, `last_user_text`, `directive`, `tools`, `tool_results`, `answer`, `tool_call`.
`traceparent` is in `headers`; source address in `source`.
