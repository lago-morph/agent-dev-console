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

## Scripts (a `#script:` line in the newest user message that has one)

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
| `#script:delay <s>` | waits, then `delayed <s>s` |
| `#script:stream <n> <ms>` | `tok0 … tok<n-1>`, streamed as n deltas `<ms>` apart (non-streaming: waits n·ms) |
| `#script:fail` | HTTP 500 `api_error` |

Shell tool: the first offered tool whose name matches `SHELL_TOOL_REGEX`
(`shell|bash|exec|command|run|terminal`) or exactly `SHELL_TOOL`; its argument is `SHELL_TOOL_ARG`,
else the first required string property, else `command`. **Provisional:** kagent's shell tool
name/schema and the Connection's agent-visible address form (FR-102) are not known yet — adjust
via env or the directive's `<connection>` (pass a full URL) once SP-21 reports.

## Records

Stubkit record (full body up to 1 MiB) plus `llm`: `auth` (`ok`/`open`/`rejected`), `model`,
`stream`, `members` (top-level JSON keys, sorted — presence of `temperature`, `top_k`, …),
`system`, `last_user_text`, `directive`, `tools`, `tool_results`, `answer`, `tool_call`.
`traceparent` is in `headers`; source address in `source`.
