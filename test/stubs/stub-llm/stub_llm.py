"""stub-llm (08 §3.3): deterministic Anthropic Messages API endpoint. Python stdlib only.

Main listener PORT (8080), plain HTTP, and HTTPS_PORT (8443), TLS with the certificate from
TLS_CERT / TLS_KEY (default /tls/tls.crt, /tls/tls.key, a cert-manager Certificate Secret; started as
soon as both files exist). Both serve:
  POST /v1/messages, POST /anthropic/v1/messages   Anthropic Messages API (stream false / true)
  GET  /v1/models,   GET  /anthropic/v1/models     a one-entry model list
  /openai/...                                      501 (OpenAI mode is post-MVP, 00 §21.8)
Admin listener ADMIN_PORT (9090): GET/DELETE /_requests, GET /healthz (stubkit).

API key: x-api-key, or Authorization: Bearer. Accepted keys are the contents of the files in
KEYS_DIR (default /etc/stub-llm/keys, one key per file, e.g. a mounted Secret). If KEYS_DIR has no
files, any non-empty key is accepted ("open" mode). Otherwise a wrong or missing key gets 401.
The key headers are recorded only as hashes (REDACT_HEADERS, default "x-api-key,authorization").

Every request is recorded (stubkit record, full raw body up to 1 MiB) plus "llm":
  auth ("ok" | "open" | "rejected"), model, stream, members (top-level JSON keys, sorted), system
  (effective system prompt: a string, or the text blocks joined by "\n\n"), last_user_text,
  directive, tools (names), tool_results (texts of tool_result blocks in the last user message),
  answer (what was returned), tool_call (if the answer is a tool call).

Scripts: lines "#script:<cmd> ..." in the text of the newest user message that has one (see
README.md). One directive gives the answer; "#script:delay <s>" lines before or after it add a wait.
"""

import json
import os
import re
import shlex
import threading
import time
import uuid

import stubkit

SHELL_TOOL_RE = re.compile(os.environ.get("SHELL_TOOL_REGEX", r"shell|bash|exec|command|run|terminal"), re.I)


def load_keys():
    d = os.environ.get("KEYS_DIR", "/etc/stub-llm/keys")
    keys = set()
    if os.path.isdir(d):
        for f in os.listdir(d):
            p = os.path.join(d, f)
            if not f.startswith("..") and os.path.isfile(p):
                with open(p) as fh:
                    v = fh.read().strip()
                    if v:
                        keys.add(v)
    return keys


def text_of(content):
    if isinstance(content, str):
        return content
    out = []
    for b in content or []:
        if isinstance(b, dict) and b.get("type") == "text":
            out.append(b.get("text", ""))
    return "\n".join(out)


def tool_results_of(content):
    res = []
    if isinstance(content, list):
        for b in content:
            if isinstance(b, dict) and b.get("type") == "tool_result":
                c = b.get("content")
                res.append(text_of(c) if not isinstance(c, str) else c)
    return res


def last_user(messages):
    for m in reversed(messages or []):
        if m.get("role") == "user":
            return m
    return {}


def directives(messages):
    """The '#script:' lines, in order, of the newest user message that has one (so that they still
    apply after a tool round trip)."""
    for m in reversed(messages or []):
        if m.get("role") != "user":
            continue
        ds = [line.strip()[len("#script:"):].strip() for line in text_of(m.get("content")).splitlines()
              if line.strip().startswith("#script:")]
        if ds:
            return ds
    return []


def is_delay(directive):
    return directive.partition(" ")[0] == "delay"


def delay_seconds(directive):
    return float(directive.partition(" ")[2].strip() or 0)


def pick_shell_tool(tools):
    name = os.environ.get("SHELL_TOOL")
    for t in tools:
        if name and t.get("name") == name:
            break
        if not name and SHELL_TOOL_RE.search(t.get("name", "")):
            break
    else:
        return None, None
    schema = t.get("input_schema") or {}
    props = schema.get("properties") or {}
    arg = os.environ.get("SHELL_TOOL_ARG")
    if not arg:
        req = [p for p in schema.get("required") or [] if (props.get(p) or {}).get("type") == "string"]
        arg = req[0] if req else ("command" if "command" in props or not props else next(iter(props)))
    return t["name"], arg


GIT_HEADING_RE = re.compile(r"^## Git repository (\S+) \(system-generated\)\s*$")
GIT_DIR_RE = re.compile(r"up-to-date clone in (\S+?):?\s*$")


def git_section(system, name):
    """(directory, clone instructions) of the generated git section for GitRepository name: the
    indented lines after the heading (06 §5.2 template), dedented. ValueError if there is none."""
    lines = system.splitlines()
    for i, line in enumerate(lines):
        m = GIT_HEADING_RE.match(line.strip())
        if not m or m.group(1) != name:
            continue
        d, steps = None, []
        for nxt in lines[i + 1:]:
            if nxt.startswith("## "):
                break
            if d is None:
                dm = GIT_DIR_RE.search(nxt)
                if dm:
                    d = dm.group(1)
                continue
            if not nxt.startswith(" ") or not nxt.strip():
                if steps:
                    break
                continue
            steps.append(nxt)
        if not d or not steps:
            raise ValueError("git section %s has no directory or no instructions" % name)
        ind = min(len(x) - len(x.lstrip(" ")) for x in steps)
        return d, "\n".join(x[ind:] for x in steps)
    raise ValueError("no git section for %s in the system prompt" % name)


def shell_command(cmd, args, system=None):
    if cmd == "http":
        # #script:http <METHOD> <connection> <path> [header=value ...]
        method, conn, path = args[0], args[1], args[2] if len(args) > 2 else "/"
        base = conn if "://" in conn else "http://" + conn
        hdrs = " ".join("-H %s" % shlex.quote(h.replace("=", ": ", 1)) for h in args[3:])
        return "curl -s -o /dev/null -w '%%{http_code}' -X %s %s %s" % (
            shlex.quote(method), hdrs, shlex.quote(base.rstrip("/") + path))
    if cmd == "git":
        # #script:git <clone|fetch|push> <gitrepository> [branch]: runs the clone instructions of
        # the "## Git repository <gitrepository> (system-generated)" section of the system prompt
        # (06 §5.2 git.<c>) as they are written; fetch then also fetches <branch>; push then pushes
        # HEAD to <branch> without a new commit (SP-21 g6). Answer: exit code and HEAD SHA.
        op, repo = args[0], args[1]
        br = args[2] if len(args) > 2 else ""
        if op not in ("clone", "fetch", "push"):
            raise ValueError("unknown git operation %s" % op)
        if op == "push" and not br:
            raise ValueError("push needs a branch")
        d, steps = git_section(system or "", repo)
        c = "{\n%s\n}" % steps
        if op == "fetch" and br:
            c += " && git -C %s fetch origin %s" % (shlex.quote(d), shlex.quote(br))
        elif op == "push":
            c += " && git -C %s push origin %s" % (shlex.quote(d), shlex.quote("HEAD:refs/heads/" + br))
        return "%s; rc=$?; echo \"exit=$rc head=$(git -C %s rev-parse HEAD 2>/dev/null)\"" % (c, shlex.quote(d))
    # sh
    return "sh -c %s; echo \"exit=$?\"" % shlex.quote(" ".join(args))


class LLM(stubkit.RecordingHandler):

    def respond(self, rec, body):
        path = rec["path"]
        p = path[len("/anthropic"):] if path.startswith("/anthropic/") else path
        if path.startswith("/openai/"):
            return self.send_json(501, {"error": "OpenAI mode is post-MVP (00 §21.8)"})
        if self.command == "GET" and p == "/v1/models":
            return self.send_json(200, {"data": [{"type": "model", "id": "stub-model", "display_name": "stub"}],
                                        "has_more": False, "first_id": "stub-model", "last_id": "stub-model"})
        if not (self.command == "POST" and p == "/v1/messages"):
            return self.send_json(404, {"type": "error", "error": {"type": "not_found_error", "message": "not found"}})

        key = self.headers.get("x-api-key") or ""
        if not key and (self.headers.get("authorization") or "").lower().startswith("bearer "):
            key = self.headers["authorization"][7:].strip()
        keys = load_keys()
        auth = "open" if not keys and key else ("ok" if key in keys else "rejected")
        info = {"auth": auth}
        try:
            req = json.loads(body or b"{}")
        except ValueError:
            req = None
        if not isinstance(req, dict):
            self.recorder.update(self.seq, llm=info)
            return self.send_json(400, {"type": "error", "error": {"type": "invalid_request_error", "message": "body is not a JSON object"}})
        sysp = req.get("system")
        system = sysp if isinstance(sysp, str) or sysp is None else "\n\n".join(
            b.get("text", "") for b in sysp if isinstance(b, dict))
        msgs = req.get("messages") or []
        lu = last_user(msgs)
        tools = req.get("tools") or []
        ds = directives(msgs)
        others = [d for d in ds if not is_delay(d)]
        # "#script:delay 30" followed by another directive: wait, then answer as the other one says
        directive = (others or ds or [None])[-1]
        info.update(model=req.get("model"), stream=bool(req.get("stream")), members=sorted(req.keys()),
                    system=system, last_user_text=text_of(lu.get("content")), directive=directive,
                    tools=[t.get("name") for t in tools], tool_results=tool_results_of(lu.get("content")))
        if auth == "rejected":
            self.recorder.update(self.seq, llm=info)
            return self.send_json(401, {"type": "error", "error": {"type": "authentication_error", "message": "invalid x-api-key"}})

        answer, tool_call, delay, stream_n, stream_ms = self.script(directive, info, system, lu, tools)
        if others:
            delay = sum(delay_seconds(d) for d in ds if is_delay(d))
        info.update(answer=answer, tool_call=tool_call)
        self.recorder.update(self.seq, llm=info)
        if delay:
            time.sleep(delay)
        if answer is None and tool_call is None:  # #script:fail
            return self.send_json(500, {"type": "error", "error": {"type": "api_error", "message": "stub-llm scripted failure"}})
        model = req.get("model") or "stub-model"
        if req.get("stream"):
            return self.stream(model, answer, tool_call, stream_n, stream_ms)
        if stream_n:
            time.sleep(stream_n * stream_ms / 1000.0)
        content = [{"type": "text", "text": answer}] if tool_call is None else [tool_call]
        return self.send_json(200, {
            "id": "msg_stub_" + uuid.uuid4().hex[:24], "type": "message", "role": "assistant", "model": model,
            "content": content, "stop_reason": "end_turn" if tool_call is None else "tool_use",
            "stop_sequence": None, "usage": {"input_tokens": max(1, len(body) // 4), "output_tokens": max(1, len(answer or "") // 4)}})

    def script(self, directive, info, system, lu, tools):
        """Returns (answer, tool_call, delay_s, stream_n, stream_ms)."""
        results = info["tool_results"]
        if not directive:
            return "stub-llm: ok", None, 0, 0, 0
        cmd, _, rest = directive.partition(" ")
        rest = rest.strip()
        if cmd == "answer":
            return rest, None, 0, 0, 0
        if cmd == "echo-system":
            return system or "", None, 0, 0, 0
        if cmd == "echo-input":
            return text_of(lu.get("content")), None, 0, 0, 0
        if cmd == "echo-tools":
            return ",".join(info["tools"]), None, 0, 0, 0
        if cmd == "delay":
            s = float(rest or 0)
            return "delayed %gs" % s, None, s, 0, 0
        if cmd == "stream":
            a = (rest.split() + ["5", "200"])[:2]
            n, ms = int(a[0]), int(a[1])
            return "".join("tok%d " % i for i in range(n)).strip(), None, 0, n, ms
        if cmd == "fail":
            return None, None, 0, 0, 0
        if cmd in ("http", "git", "sh"):
            if results:  # second turn: the tool ran; answer with its output
                return results[-1].strip(), None, 0, 0, 0
            name, arg = pick_shell_tool(tools)
            if not name:
                return "stub-llm: no shell tool offered (tools: %s)" % ",".join(info["tools"]), None, 0, 0, 0
            try:
                command = shell_command(cmd, shlex.split(rest), system)
            except (IndexError, ValueError) as e:
                return "stub-llm: bad #script:%s directive: %s" % (cmd, e), None, 0, 0, 0
            return None, {"type": "tool_use", "id": "toolu_stub_" + uuid.uuid4().hex[:20],
                          "name": name, "input": {arg: command}}, 0, 0, 0
        return "stub-llm: unknown directive %s" % cmd, None, 0, 0, 0

    def stream(self, model, answer, tool_call, n, ms):
        mid = "msg_stub_" + uuid.uuid4().hex[:24]
        self.start_sse()
        ev = self.sse_event
        ev({"type": "message_start", "message": {"id": mid, "type": "message", "role": "assistant", "model": model,
            "content": [], "stop_reason": None, "stop_sequence": None,
            "usage": {"input_tokens": 1, "output_tokens": 1}}}, "message_start")
        if tool_call is None:
            ev({"type": "content_block_start", "index": 0, "content_block": {"type": "text", "text": ""}}, "content_block_start")
            ev({"type": "ping"}, "ping")
            pieces = [w + (" " if i < n - 1 else "") for i, w in enumerate(answer.split(" "))] if n else [answer]
            for i, piece in enumerate(pieces):
                if n and i:
                    time.sleep(ms / 1000.0)
                ev({"type": "content_block_delta", "index": 0, "delta": {"type": "text_delta", "text": piece}}, "content_block_delta")
            stop = "end_turn"
        else:
            ev({"type": "content_block_start", "index": 0, "content_block": dict(tool_call, input={})}, "content_block_start")
            ev({"type": "content_block_delta", "index": 0,
                "delta": {"type": "input_json_delta", "partial_json": json.dumps(tool_call["input"])}}, "content_block_delta")
            stop = "tool_use"
        ev({"type": "content_block_stop", "index": 0}, "content_block_stop")
        ev({"type": "message_delta", "delta": {"stop_reason": stop, "stop_sequence": None},
            "usage": {"output_tokens": max(1, len(answer or "") // 4)}}, "message_delta")
        ev({"type": "message_stop"}, "message_stop")
        self.end_chunks()
        return 200


def main():
    rec = stubkit.Recorder()
    stubkit.serve_admin(rec)
    h = stubkit.make_handler(LLM, rec, "main",
                             redact_headers=stubkit.env_set("REDACT_HEADERS", "x-api-key,authorization"))
    port = int(os.environ.get("PORT", "8080"))
    stubkit.log("keys", mode="checked" if load_keys() else "open")
    stubkit.start(stubkit.Server(("", port), h), "main")

    cert = os.environ.get("TLS_CERT", "/tls/tls.crt")
    key = os.environ.get("TLS_KEY", "/tls/tls.key")
    https_port = int(os.environ.get("HTTPS_PORT", "8443"))

    def tls_when_ready():
        waited = False
        while not (os.path.exists(cert) and os.path.exists(key)):
            if not waited:
                stubkit.log("waiting for TLS certificate", cert=cert)
                waited = True
            time.sleep(5)
        hs = stubkit.make_handler(LLM, rec, "https",
                                  redact_headers=stubkit.env_set("REDACT_HEADERS", "x-api-key,authorization"))
        stubkit.start(stubkit.TLSServer(("", https_port), hs, cert, key), "https")

    threading.Thread(target=tls_when_ready, daemon=True).start()
    stubkit.wait_forever()


if __name__ == "__main__":
    main()
