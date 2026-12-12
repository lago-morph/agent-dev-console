"""stub-mcp (08 §3.3): minimal remote MCP server (streamable HTTP transport) with one tool,
adc_probe_tool. Python stdlib only.

Main listener PORT (8080), path MCP_PATH (default /mcp):
  POST  JSON-RPC 2.0 (single message): initialize, notifications/* (202, no body), ping,
        tools/list, tools/call (adc_probe_tool) -> application/json responses
        initialize returns header Mcp-Session-Id; the server does not require it afterwards
  GET   405 (no server-initiated SSE stream; allowed by the transport spec)
  DELETE 200 (session end)
Admin listener ADMIN_PORT (9090): GET/DELETE /_requests, GET /healthz (stubkit). Each record also
carries "mcp_method" and, for tools/call, "tool" and "arguments".

adc_probe_tool(text?: string) answers "adc_probe_tool: ok" plus " <text>" when given.
"""

import json
import os
import uuid

import stubkit

TOOL = {
    "name": "adc_probe_tool",
    "description": "Test probe tool of the agent-dev-console test environment. Returns 'adc_probe_tool: ok'.",
    "inputSchema": {"type": "object", "properties": {"text": {"type": "string", "description": "optional text echoed back"}}},
}
PROTOCOLS = ("2025-06-18", "2025-03-26", "2025-11-25")


class MCP(stubkit.RecordingHandler):
    def respond(self, rec, body):
        path = os.environ.get("MCP_PATH", "/mcp")
        if rec["path"].rstrip("/") != path:
            return self.send_json(404, {"error": "not found"})
        if self.command == "GET":
            return self.send_json(405, {"error": "no SSE stream"}, {"Allow": "POST, DELETE"})
        if self.command == "DELETE":
            return self.send_json(200, {"ok": True})
        if self.command != "POST":
            return self.send_json(405, {"error": "method not allowed"}, {"Allow": "POST, DELETE"})
        try:
            req = json.loads(body)
        except ValueError:
            return self.send_json(400, {"jsonrpc": "2.0", "id": None, "error": {"code": -32700, "message": "Parse error"}})
        if not isinstance(req, dict):
            return self.send_json(400, {"jsonrpc": "2.0", "id": None, "error": {"code": -32600, "message": "batches not supported"}})
        method, rid, params = req.get("method"), req.get("id"), req.get("params") or {}
        self.recorder.update(self.seq, mcp_method=method)
        if "id" not in req:  # notification
            self.send_response(202)
            self.send_header("Content-Length", "0")
            self.end_headers()
            return 202

        def ok(result, headers=None):
            return self.send_json(200, {"jsonrpc": "2.0", "id": rid, "result": result}, headers)

        if method == "initialize":
            pv = params.get("protocolVersion")
            return ok({"protocolVersion": pv if pv in PROTOCOLS else PROTOCOLS[0],
                       "capabilities": {"tools": {"listChanged": False}},
                       "serverInfo": {"name": "stub-mcp", "version": "0.1.0"}},
                      {"Mcp-Session-Id": uuid.uuid4().hex})
        if method == "ping":
            return ok({})
        if method == "tools/list":
            return ok({"tools": [TOOL]})
        if method == "tools/call":
            name, args = params.get("name"), params.get("arguments") or {}
            self.recorder.update(self.seq, tool=name, arguments=args)
            if name != TOOL["name"]:
                return self.send_json(200, {"jsonrpc": "2.0", "id": rid, "error": {"code": -32602, "message": "Unknown tool: %s" % name}})
            text = "adc_probe_tool: ok" + (" %s" % args["text"] if args.get("text") else "")
            return ok({"content": [{"type": "text", "text": text}], "isError": False})
        return self.send_json(200, {"jsonrpc": "2.0", "id": rid, "error": {"code": -32601, "message": "Method not found"}})


def main():
    rec = stubkit.Recorder()
    stubkit.serve_admin(rec)
    h = stubkit.make_handler(MCP, rec, "main", redact_headers=stubkit.env_set("REDACT_HEADERS"))
    stubkit.start(stubkit.Server(("", int(os.environ.get("PORT", "8080"))), h), "main")
    stubkit.wait_forever()


if __name__ == "__main__":
    main()
