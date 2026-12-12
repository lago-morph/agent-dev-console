# stub-mcp

Minimal remote MCP server, streamable HTTP transport (08 §3.3), one tool `adc_probe_tool`.
URL: `http://stub-mcp.adc-stubs.svc:8080/mcp` (admin 9090).

* `POST /mcp` single JSON-RPC messages, `application/json` answers: `initialize` (echoes a known
  `protocolVersion` — 2025-06-18, 2025-03-26, 2025-11-25 — and returns `Mcp-Session-Id`; the id is
  not enforced afterwards), notifications → 202, `ping`, `tools/list`, `tools/call`.
* `GET /mcp` → 405 (no server-initiated SSE stream), `DELETE /mcp` → 200.
* `adc_probe_tool({text?})` → `adc_probe_tool: ok[ <text>]`.

Records add `mcp_method` and, for `tools/call`, `tool` and `arguments`.
Not yet checked against kagent's MCP client (RemoteMCPServer) — SP-27 will show whether the
JSON-only (no SSE) answers suffice.
