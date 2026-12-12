#!/usr/bin/env python3
"""SP-35 case driver (called by run.sh). Python stdlib only; talks to the cluster via kubectl exec.

Usage: cases.py PHASE   (PHASE = conflict-a | conflict-b | merged | guarded | probes | kagent)
Prints one line per case: PASS / FAIL / OBSERVED <case> <fact>. Exit code = number of FAILs.
"""
import base64, hashlib, hmac, json, os, subprocess, sys, time, uuid

CTX = os.environ.get("KCTX", "kind-agent-dev-console-dev")
GW = "http://sp35-ingress.spike-sp35.svc.cluster.local:8080"
REC_ADMIN = "http://agent-recorder.adc-stubs.svc:9090/_requests"
REC_A2A = "http://agent-recorder.adc-stubs.svc.cluster.local:8083/agents/adc-runtime/sp35-agent"
KAGENT_A2A = "http://kagent-controller.kagent.svc.cluster.local:8083/agents/adc-runtime/sp35-agent"
SECRET = "whsec_dGVzdHNlY3JldHRlc3RzZWNyZXQ="   # test-only webhook secret (nothing verifies it here)
PRE_DOC = "PR event"                            # preamble of 11-policies-doc-shape.yaml / 30-kagent.yaml
PRE_ESC = "PR \"event\" \\ 'x'\nline2"           # preamble of 12/13 (CEL-literal escaped there)
FAILS = 0


def out(kind, case, msg):
    global FAILS
    if kind == "FAIL":
        FAILS += 1
    print(f"{kind:8} {case}: {msg}", flush=True)


def check(case, ok, msg, observed=False):
    out("OBSERVED" if observed else ("PASS" if ok else "FAIL"), case, msg)


def kexec(deploy, args, stdin=None, timeout=180):
    cmd = ["kubectl", "--context", CTX, "-n", "adc-stubs", "exec"] + (["-i"] if stdin is not None else []) + [
        f"deploy/{deploy}", "--"] + args
    p = subprocess.run(cmd, input=stdin, capture_output=True, timeout=timeout)
    return p.stdout


def curl(method, url, headers=(), body=None, timeout=60):
    """Raw HTTP via curl in a2a-caller. Returns (status, {lower header: value}, body bytes)."""
    args = ["curl", "-s", "-i", "-m", str(timeout), "-H", "Expect:"]
    args += ["--head", url] if method == "HEAD" else ["-X", method, url]
    for h in headers:
        args += ["-H", h]
    if body is not None:
        args += ["--data-binary", "@-"]
    raw = kexec("a2a-caller", args, stdin=body, timeout=timeout + 30)
    while True:
        head, _, rest = raw.partition(b"\r\n\r\n")
        lines = head.decode("latin-1").split("\r\n")
        status = int(lines[0].split()[1]) if lines and lines[0].startswith("HTTP/") else 0
        if status != 100:
            break
        raw = rest
    hdrs = {}
    for ln in lines[1:]:
        k, _, v = ln.partition(":")
        hdrs[k.strip().lower()] = v.strip()
    return status, hdrs, rest


def hook(mode, url, body=None, headers=(), extra=()):
    """hook-sender (signed). Returns (status, body str, parsed json or None)."""
    args = ["env", f"HOOK_SECRET={SECRET}", "hook-sender", mode, url]
    for h in headers:
        args += ["-H", h]
    args += list(extra)
    stdin = None
    if body is not None:
        args += ["--body-file", "/dev/stdin"]
        stdin = body
    lines = [json.loads(l) for l in kexec("hook-sender", args, stdin=stdin).decode().splitlines() if l.startswith("{")]
    end = [l for l in lines if l.get("event") == "end"]
    if not end:
        return 0, "", None
    return end[-1]["status"], end[-1]["body"], end[-1].get("json")


def records(since=0):
    raw = kexec("a2a-caller", ["curl", "-s", f"{REC_ADMIN}?since={since}"])
    return json.loads(raw)["requests"]


def last_seq():
    """Current record seq without downloading all records: agent-recorder answers a non-JSON-RPC
    POST with {"ok": true, "recorded": <seq>} (records are shared between spikes; never DELETE)."""
    raw = kexec("a2a-caller", ["curl", "-s", "-X", "POST", "http://agent-recorder.adc-stubs.svc.cluster.local:8083/sp35-seq-probe", "-d", "x"])
    return json.loads(raw)["recorded"]


def rec_by_marker(marker, since):
    time.sleep(0.3)
    return [r for r in records(since) if marker in json.dumps(r["headers"]) or marker in (r.get("body") or "")]


def hdr(rec, name):
    return [v for k, v in rec["headers"] if k.lower() == name.lower()]


def wrapped_text(rec):
    b = json.loads(rec["body"])
    return b, b["params"]["message"]["parts"][0]["text"]


def check_envelope(case, b, marker_note=""):
    ok = (b.get("jsonrpc") == "2.0" and isinstance(b.get("id"), str) and b.get("method") == "SendMessage"
          and b["params"].get("configuration") == {"returnImmediately": True}
          and b["params"]["message"]["role"] == "ROLE_USER" and len(b["params"]["message"]["messageId"]) == 36
          and len(b["params"]["message"]["parts"]) == 1)
    check(case + "-envelope", ok, "A2A 1.0 SendMessage envelope (jsonrpc 2.0, id uuid string, returnImmediately, "
          "ROLE_USER, messageId uuid, one text part)" + marker_note)


def expected_text(pre, event, delivery, body):
    return f"{pre}\n\nX-GitHub-Event: {event}\nX-GitHub-Delivery: {delivery}\n\n" + body


def recorder_task(task_id):
    body = json.dumps({"jsonrpc": "2.0", "id": 1, "method": "GetTask", "params": {"id": task_id}}).encode()
    raw = kexec("a2a-caller", ["curl", "-s", "-X", "POST", REC_A2A, "-H", "Content-Type: application/json",
                               "-H", "A2A-Version: 1.0", "--data-binary", "@-"], stdin=body)
    try:
        return json.loads(raw)
    except ValueError:
        return {}


def jwt():
    def b64(b):
        return base64.urlsafe_b64encode(b).rstrip(b"=").decode()
    h = b64(b'{"alg":"HS256","typ":"JWT"}')
    p = b64(json.dumps({"iss": "sp35", "sub": "endpoint:sp35-hook", "exp": int(time.time()) + 600}).encode())
    s = b64(hmac.new(b"sp35", f"{h}.{p}".encode(), hashlib.sha256).digest())
    return f"{h}.{p}.{s}"


# ---------------------------------------------------------------------------------------------

def phase_conflict(which):
    """06 doc shape: rewrite policy + webhook policy both set traffic.transformation on ep-ep-hook."""
    since = last_seq()
    m = f"sp35-c{which}-{uuid.uuid4().hex[:8]}"
    st, h, body = curl("POST", f"{GW}/ep-hook/sp35-agent/tasks/42?x=1&y=2",
                       [f"X-GitHub-Delivery: {m}", "Content-Type: application/json"], b'{"a":1}')
    recs = rec_by_marker(m, since)
    if not recs:
        return check(f"conflict-{which}", False, f"nothing recorded (status {st})")
    r = recs[-1]
    wrapped = r.get("a2a_method") == "SendMessage" and "PR event" in r["body"]
    older = "rewrite (created first)" if which == "a" else "webhook (created first)"
    check(f"conflict-{which}", False if which == "a" and wrapped else True,
          f"older policy = {older}: status {st} body {body[:60]!r}; recorded target {r['target']!r}, "
          f"body wrapped={wrapped} -> applied transformation: {'webhook' if wrapped else 'rewrite'} only "
          f"(no merge of the two transformations)", observed=True)


def phase_merged():
    """12-policies-merged.yaml: doc expressions, :path moved into the webhook policy."""
    # M1 JSON webhook (Standard Webhooks signed by hook-sender), rest + query
    since = last_seq()
    m = f"sp35-m1-{uuid.uuid4().hex[:8]}"
    body = '{"action":"opened","number":42,"marker":"%s"}' % m
    st, rb, rj = hook("valid", f"{GW}/ep-hook/sp35-agent/tasks/42?x=1&y=2", body.encode(),
                      ["X-GitHub-Event: pull_request", f"X-GitHub-Delivery: {m}"])
    recs = rec_by_marker(m, since)
    check("M1-status", st == 202 and rj and set(rj) == {"taskId"}, f"sender got {st} {rb}")
    if recs:
        r = recs[-1]
        b, text = wrapped_text(r)
        check("M1-target", r["target"] == "/agents/adc-runtime/sp35-agent", f"recorded target {r['target']!r} (rest and query dropped)")
        check("M1-headers", hdr(r, "a2a-version") == ["1.0"] and hdr(r, "content-type") == ["application/json"],
              f"A2A-Version {hdr(r, 'a2a-version')}, Content-Type {hdr(r, 'content-type')}, Content-Length {hdr(r, 'content-length')} (body {r['body_len']} B)")
        check_envelope("M1", b)
        check("M1-text", text == expected_text(PRE_ESC, "pull_request", m, body), f"text = {text!r}")
        t = recorder_task(rj["taskId"]) if rj else {}
        check("M1-taskid", t.get("result", {}).get("id") == (rj or {}).get("taskId"),
              f"202 taskId is result.task.id of the backend answer (GetTask on recorder: {t.get('result', {}).get('status', {}).get('state')})")
        check("M1-sig-headers", True, f"webhook-id/-timestamp/-signature forwarded unchanged: {bool(hdr(r, 'webhook-signature'))} (the proxy strips them in the design)", observed=True)
    else:
        check("M1-record", False, "nothing recorded")

    # M2 non-JSON text with characters that would break naive string building
    since = last_seq()
    m = f"sp35-m2-{uuid.uuid4().hex[:8]}"
    body = f'{m} "quoted" \\back\\slash\n\tnew line"}}]}} \' ${{x}} äöü 日本   end'
    st, _, data = curl("POST", f"{GW}/ep-hook/sp35-agent", ["Content-Type: text/plain; charset=utf-8", f"X-GitHub-Delivery: {m}"], body.encode())
    recs = rec_by_marker(m, since)
    if recs:
        b, text = wrapped_text(recs[-1])
        check("M2-nonjson", st == 202 and text == expected_text(PRE_ESC, "", m, body),
              f"{st}; text byte-identical incl. quotes/backslashes/newlines/unicode: {text == expected_text(PRE_ESC, '', m, body)}; missing X-GitHub-Event -> empty value")
    else:
        check("M2-nonjson", False, f"{st} nothing recorded")

    # M3 non-UTF-8 body (hook-sender, binary)
    since = last_seq()
    m = f"sp35-m3-{uuid.uuid4().hex[:8]}"
    raw = m.encode() + b" \xff\xfe\x00\x80\xc3\x28 end"
    st, rb, rj = hook("valid", f"{GW}/ep-hook/sp35-agent", raw, [f"X-GitHub-Delivery: {m}"], ["--content-type", "application/octet-stream"])
    recs = rec_by_marker(m, since)
    if recs:
        b, text = wrapped_text(recs[-1])
        tail = text.split("\n\n")[-1]
        check("M3-non-utf8", st == 202, f"{st}; body {raw!r} arrives as text {tail!r} "
              f"(= bytes decoded lossily: invalid bytes -> U+FFFD, NUL kept as \\u0000; equals Python decode('utf-8','replace'): {tail == raw.decode('utf-8', 'replace')})", observed=True)
    else:
        check("M3-non-utf8", False, f"{st} nothing recorded")

    # M4 A2A JSON-RPC bodies (A-41): wrapped like any other body
    for mode in ("a2a-sync", "a2a-stream", "a2a-gettask", "a2a-cancel"):
        since = last_seq()
        m = f"sp35-m4-{mode}-{uuid.uuid4().hex[:6]}"
        extra = ["--text", m] if mode in ("a2a-sync", "a2a-stream") else ["--task-id", m]
        st, rb, rj = hook(mode, f"{GW}/ep-hook/sp35-agent", None, [f"X-GitHub-Delivery: {m}"], extra)
        recs = rec_by_marker(m, since)
        if recs:
            b, text = wrapped_text(recs[-1])
            inner = json.loads(text.split("\n\n", 2)[2])
            check(f"M4-{mode}", st == 202 and b["method"] == "SendMessage" and recs[-1]["a2a_method"] == "SendMessage",
                  f"{st} {rb}; outer method SendMessage, inner (text) method {inner.get('method')} kept verbatim")
        else:
            check(f"M4-{mode}", False, f"{st} nothing recorded")

    # M5 empty POST body
    since = last_seq()
    m = f"sp35-m5-{uuid.uuid4().hex[:8]}"
    st, _, data = curl("POST", f"{GW}/ep-hook/sp35-agent", [f"X-GitHub-Delivery: {m}"], b"")
    recs = rec_by_marker(m, since)
    ok = bool(recs) and wrapped_text(recs[-1])[1] == expected_text(PRE_ESC, "", m, "")
    check("M5-empty", st == 202 and ok, f"{st} {data[:60]!r}; wrapped with empty body text")

    # M6 size boundary with the default buffer (no buffer policy)
    for n in (2096695, 2096696, 2 * 1024 * 1024):
        st, _, data = curl("POST", f"{GW}/ep-hook/sp35-agent", ["Content-Type: text/plain"], b"a" * n)
        check(f"M6-size-{n}", True, f"{st} {data[:40]!r}", observed=True)

    # M7 non-POST with the doc's response transformation
    st, h, data = curl("GET", f"{GW}/ep-hook/sp35-agent/.well-known/agent-card.json")
    check("M7-get", st == 405, f"{st} {data[:40]!r} allow={h.get('allow')} (doc expects 405; gateway log: response transformation ran on the direct response: 'No such key: result')", observed=True)

    # M8 repeated included header
    st, _, data = curl("POST", f"{GW}/ep-hook/sp35-agent", ["X-GitHub-Event: a", "X-GitHub-Event: b"], b"x")
    check("M8-repeated-header", st == 202, f"{st} {data[:40]!r} (request.headers[name] is a list for a repeated header; string + list fails)", observed=True)


def phase_guarded():
    """13-policies-guarded.yaml."""
    for meth in ("GET", "PUT", "DELETE", "PATCH", "OPTIONS", "HEAD"):
        since = last_seq()
        m = f"sp35-g1-{meth}-{uuid.uuid4().hex[:6]}"
        st, h, data = curl(meth, f"{GW}/ep-hook/sp35-agent/.well-known/agent-card.json", [f"X-GitHub-Delivery: {m}"], timeout=5)
        reached = bool(rec_by_marker(m, since))
        exp_body = b"" if meth == "HEAD" else b'{"error":"methodNotAllowed"}'
        check(f"G1-{meth}", st == 405 and h.get("allow") == "POST" and h.get("content-type") == "application/json"
              and data == exp_body and not reached,
              f"{st} allow={h.get('allow')} content-type={h.get('content-type')} body={data!r}; backend reached: {reached}")

    since = last_seq()
    m = f"sp35-g2-{uuid.uuid4().hex[:8]}"
    st, _, data = curl("POST", f"{GW}/ep-hook/sp35-agent", ["X-GitHub-Event: a", "X-GitHub-Event: b", f"X-GitHub-Delivery: {m}"], b"x")
    recs = rec_by_marker(m, since)
    ok = bool(recs) and wrapped_text(recs[-1])[1] == expected_text(PRE_ESC, "a,b", m, "x")
    check("G2-repeated-header", st == 202 and ok, f"{st}; join() renders 'X-GitHub-Event: a,b'")

    for n in (2 * 1024 * 1024, 3 * 1024 * 1024, 10 * 1024 * 1024):
        since = last_seq()
        m = f"sp35-g3-{n}-{uuid.uuid4().hex[:6]}"
        st, _, data = curl("POST", f"{GW}/ep-hook/sp35-agent", ["Content-Type: text/plain", f"X-GitHub-Delivery: {m}"], b"a" * n, timeout=120)
        recs = rec_by_marker(m, since)
        bl = recs[-1]["body_len"] if recs else None
        check(f"G3-size-{n}", st == 202 and bl and bl > n, f"{st}; wrapped body arrived with {bl} B (buffer.request.maxBytes 16Mi)")
    n = 17 * 1024 * 1024
    st, _, data = curl("POST", f"{GW}/ep-hook/sp35-agent", ["Content-Type: text/plain"], b"a" * n, timeout=120)
    check(f"G3-size-{n}", True, f"above maxBytes 16Mi: {st} {data[:40]!r}", observed=True)

    since = last_seq()
    m = f"sp35-g4-{uuid.uuid4().hex[:8]}"
    body = '{"marker":"%s"}' % m
    st, rb, rj = hook("valid", f"{GW}/ep-hook/sp35-agent/x?q=1", body.encode(), ["X-GitHub-Event: push", f"X-GitHub-Delivery: {m}"])
    recs = rec_by_marker(m, since)
    ok = bool(recs) and recs[-1]["target"] == "/agents/adc-runtime/sp35-agent" and wrapped_text(recs[-1])[1] == expected_text(PRE_ESC, "push", m, body)
    check("G4-wrap", st == 202 and rj and set(rj) == {"taskId"} and ok, f"{st} {rb}")

    st, _, _ = curl("GET", f"{GW}/ep-bearer/sp35-agent")
    check("G5-bearer-get", st == 404, f"{st} (POST-only rule, no route)")
    since = last_seq()
    m = f"sp35-g5-{uuid.uuid4().hex[:8]}"
    st, _, data = curl("POST", f"{GW}/ep-bearer/sp35-agent/x?q=1", [f"X-Marker: {m}", "Content-Type: application/json"],
                       json.dumps({"jsonrpc": "2.0", "id": 1, "method": "SendMessage", "params": {"message": {"messageId": m, "role": "ROLE_USER", "parts": [{"text": m}]}}}).encode())
    recs = rec_by_marker(m, since)
    check("G5-bearer-post", st == 200 and recs and recs[-1]["target"] == "/agents/adc-runtime/sp35-agent" and m in recs[-1]["body"],
          f"{st}; rewrite policy alone on the bearer rule: target {recs[-1]['target'] if recs else None!r}, body unchanged")


def phase_probes():
    for p, note in (("ep-err", "JSON-RPC error -32601 from backend, doc response expression"),
                    ("ep-down", "backend DNS failure, doc response expression"),
                    ("ep-err-g", "JSON-RPC error -32601 from backend, guarded response"),
                    ("ep-down-g", "backend DNS failure, guarded response")):
        st, h, data = curl("POST", f"{GW}/{p}/sp35-agent", ["Content-Type: text/plain"], b"probe")
        check(f"P-{p}", True, f"{note}: {st} {h.get('content-type')} {data[:130]!r}", observed=True)
    st, _, data = curl("POST", f"{GW}/ep-big/sp35-agent", ["Content-Type: text/plain"], b"a" * (3 * 1024 * 1024), timeout=120)
    check("P-ep-big", st == 202, f"3 MiB with buffer.request.maxBytes 16Mi: {st} {data[:60]!r}")


def phase_kagent():
    tok = jwt()
    auth = f"Authorization: Bearer {tok}"
    m = f"sp35-k1-{uuid.uuid4().hex[:8]}"
    body = '{"marker":"%s"}' % m
    t0 = time.time()
    st, rb, rj = hook("valid", f"{GW}/ep-kagent/sp35-agent", body.encode(), ["X-GitHub-Event: push", f"X-GitHub-Delivery: {m}", auth])
    dt = time.time() - t0
    check("K1-status", st == 202 and rj and set(rj) == {"taskId"}, f"{st} {rb} after {dt:.1f} s (incl. kubectl exec)")
    task = {}
    for _ in range(20):
        raw = kexec("a2a-caller", ["curl", "-s", "-X", "POST", KAGENT_A2A, "-H", auth, "-H", "A2A-Version: 1.0", "-H",
                                   "Content-Type: application/json", "--data-binary", "@-"],
                    stdin=json.dumps({"jsonrpc": "2.0", "id": 1, "method": "GetTask", "params": {"id": (rj or {}).get("taskId", "")}}).encode())
        try:
            task = json.loads(raw).get("result", {})
        except ValueError:
            task = {}
        if task.get("status", {}).get("state") in ("TASK_STATE_COMPLETED", "TASK_STATE_FAILED"):
            break
        time.sleep(2)
    hist = [p.get("text") for h in task.get("history", []) if h.get("role") == "ROLE_USER" for p in h.get("parts", [])]
    check("K1-kagent-task", task.get("id") == (rj or {}).get("taskId") and expected_text(PRE_DOC, "push", m, body) in hist,
          f"kagent GetTask: id matches 202 taskId, state {task.get('status', {}).get('state')}, user message = wrapped text: {expected_text(PRE_DOC, 'push', m, body) in hist}")

    m = f"sp35-k2-{uuid.uuid4().hex[:8]}"
    st, rb, _ = hook("a2a-stream", f"{GW}/ep-kagent/sp35-agent", None, [f"X-GitHub-Delivery: {m}", auth], ["--text", m])
    check("K2-a2a-body", st == 202, f"A2A SendStreamingMessage body wrapped, kagent: {st} {rb}")

    raw = f"sp35-k3 ".encode() + b"\xff\xfe\x00\x80 end"
    st, rb, _ = hook("valid", f"{GW}/ep-kagent/sp35-agent", raw, [auth], ["--content-type", "application/octet-stream"])
    check("K3-non-utf8", st == 202, f"non-UTF-8 (lossy, incl. NUL) accepted by kagent: {st} {rb}")

    st, h, data = curl("POST", f"{GW}/ep-kagent/sp35-agent", ["Content-Type: text/plain"], b"no identity")
    check("K4-no-jwt", True, f"without Authorization (guarded response passes kagent's answer through): {st} {data[:150]!r}", observed=True)


if __name__ == "__main__":
    ph = sys.argv[1]
    {"conflict-a": lambda: phase_conflict("a"), "conflict-b": lambda: phase_conflict("b"), "merged": phase_merged,
     "guarded": phase_guarded, "probes": phase_probes, "kagent": phase_kagent}[ph]()
    sys.exit(FAILS)
