"""agent-recorder (08 §3.3, install variant R): a recording A2A 1.0 backend. Python stdlib only.

It stands where agentgateway's A2A backend (the kagent controller, :8083) would be and records
every request exactly as received: raw request target (path and query byte for byte), all headers
(nothing redacted: the identity JWT is what the spikes look at), the full body (up to 1 MiB).

Main listener PORT (8083, kagent's controller port), plain HTTP, any method and path:
  POST with a JSON-RPC 2.0 body (header A2A-Version is recorded, not required):
    SendMessage            -> result {"task": Task}; state TASK_STATE_COMPLETED with an agent
                              message and one artifact, or TASK_STATE_WORKING when
                              params.configuration.returnImmediately is true
    SendStreamingMessage   -> text/event-stream (chunked, flushed per event): task (SUBMITTED),
                              statusUpdate (WORKING), artifactUpdate, statusUpdate (COMPLETED)
    GetTask / CancelTask   -> the stored task (CancelTask sets TASK_STATE_CANCELED); unknown id ->
                              JSON-RPC error -32001 (TaskNotFound)
    any other method       -> JSON-RPC error -32601 (method not found)
  anything else (GET, non-JSON body, ...) -> 200 {"ok": true, "recorded": <seq>}
Admin listener ADMIN_PORT (9090): GET/DELETE /_requests, GET /healthz (stubkit).

The agent's reply text is "agent-recorder: ok". A line "#script:stream <n> <interval-ms>" in the
request message's text sets the number of artifact chunks and the pause between streamed events
(default STREAM_EVENTS=1, STREAM_INTERVAL_MS=200).
"""

import json
import os
import re
import threading
import time
import uuid

import stubkit

TASKS = {}
TASKS_LOCK = threading.Lock()
REPLY = os.environ.get("REPLY_TEXT", "agent-recorder: ok")


def msg_text(msg):
    return "\n".join(p.get("text", "") for p in (msg or {}).get("parts") or [] if isinstance(p, dict))


def agent_message(ctx, task_id, text):
    return {"messageId": str(uuid.uuid4()), "contextId": ctx, "taskId": task_id,
            "role": "ROLE_AGENT", "parts": [{"text": text}]}


def status(state, msg=None):
    s = {"state": state, "timestamp": stubkit.now_rfc3339()}
    if msg:
        s["message"] = msg
    return s


class Recorder(stubkit.RecordingHandler):
    def respond(self, rec, body):
        req = None
        if self.command == "POST" and body:
            try:
                req = json.loads(body)
            except ValueError:
                req = None
        if not (isinstance(req, dict) and req.get("jsonrpc") == "2.0" and "method" in req):
            return self.send_json(200, {"ok": True, "recorded": self.seq})
        rid, method, params = req.get("id"), req["method"], req.get("params") or {}
        self.recorder.update(self.seq, a2a_method=method)

        def ok(result):
            return self.send_json(200, {"jsonrpc": "2.0", "id": rid, "result": result})

        def err(code, message):
            return self.send_json(200, {"jsonrpc": "2.0", "id": rid, "error": {"code": code, "message": message}})

        if method in ("SendMessage", "SendStreamingMessage"):
            m = params.get("message") or {}
            ctx = m.get("contextId") or str(uuid.uuid4())
            tid = str(uuid.uuid4())
            hist = [m] if m else []
            if method == "SendStreamingMessage":
                return self.stream(rid, ctx, tid, hist, msg_text(m))
            ret_now = bool((params.get("configuration") or {}).get("returnImmediately"))
            if ret_now:
                task = {"id": tid, "contextId": ctx, "status": status("TASK_STATE_WORKING"), "history": hist}
                done = dict(task, status=status("TASK_STATE_COMPLETED", agent_message(ctx, tid, REPLY)),
                            artifacts=[{"artifactId": str(uuid.uuid4()), "parts": [{"text": REPLY}]}])
                with TASKS_LOCK:
                    TASKS[tid] = done  # GetTask afterwards sees the completed task
                return ok({"task": task})
            task = {"id": tid, "contextId": ctx, "status": status("TASK_STATE_COMPLETED", agent_message(ctx, tid, REPLY)),
                    "artifacts": [{"artifactId": str(uuid.uuid4()), "parts": [{"text": REPLY}]}], "history": hist}
            with TASKS_LOCK:
                TASKS[tid] = task
            return ok({"task": task})
        if method in ("GetTask", "CancelTask"):
            tid = params.get("id") or (params.get("name") or "").rpartition("/")[2]
            with TASKS_LOCK:
                task = TASKS.get(tid)
                if task and method == "CancelTask":
                    task = TASKS[tid] = dict(task, status=status("TASK_STATE_CANCELED"))
            return ok(task) if task else err(-32001, "Task not found")
        return err(-32601, "Method not found")

    def stream(self, rid, ctx, tid, hist, text):
        n = int(os.environ.get("STREAM_EVENTS", "1"))
        ms = int(os.environ.get("STREAM_INTERVAL_MS", "200"))
        mm = re.search(r"#script:stream\s+(\d+)(?:\s+(\d+))?", text or "")
        if mm:
            n, ms = int(mm.group(1)), int(mm.group(2) or ms)

        def ev(result):
            self.sse_event({"jsonrpc": "2.0", "id": rid, "result": result})

        def pause():
            time.sleep(ms / 1000.0)

        self.start_sse()
        ev({"task": {"id": tid, "contextId": ctx, "status": status("TASK_STATE_SUBMITTED"), "history": hist}})
        pause()
        ev({"statusUpdate": {"taskId": tid, "contextId": ctx, "status": status("TASK_STATE_WORKING")}})
        aid = str(uuid.uuid4())
        for i in range(n):
            pause()
            ev({"artifactUpdate": {"taskId": tid, "contextId": ctx, "append": i > 0, "lastChunk": i == n - 1,
                                   "artifact": {"artifactId": aid, "parts": [{"text": REPLY if n == 1 else "chunk%d " % i}]}}})
        pause()
        final = status("TASK_STATE_COMPLETED", agent_message(ctx, tid, REPLY))
        ev({"statusUpdate": {"taskId": tid, "contextId": ctx, "status": final, "final": True}})
        with TASKS_LOCK:
            TASKS[tid] = {"id": tid, "contextId": ctx, "status": final, "history": hist}
        self.end_chunks()
        return 200


def main():
    rec = stubkit.Recorder()
    stubkit.serve_admin(rec)
    h = stubkit.make_handler(Recorder, rec, "main", redact_headers=stubkit.env_set("REDACT_HEADERS"))
    stubkit.start(stubkit.Server(("", int(os.environ.get("PORT", "8083"))), h), "main")
    stubkit.wait_forever()


if __name__ == "__main__":
    main()
