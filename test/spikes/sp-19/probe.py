# Runs inside adc-stubs/a2a-caller (stdin). argv: gateway host, then raw request targets.
# Sends each target byte for byte via http.client to the gateway, then looks up the echo-origin
# record carrying the same marker header and prints one JSON line per target.
import http.client, json, sys, time, uuid, urllib.request
gw = sys.argv[1]
# Optional mode: argv[2] == "--poll", argv[3] = expected substring, argv[4] = target: resend the
# target every 0.25 s (max 120 s) until the recorded target ends with the given suffix; prints elapsed.
def records(since):
    with urllib.request.urlopen(f"http://echo-origin.adc-stubs.svc:9090/_requests?since={since}") as r:
        return json.load(r)["requests"]
start = max([r["seq"] for r in records(0)] or [0])
def one(target):
    m = uuid.uuid4().hex[:12]
    c = http.client.HTTPConnection(gw, 8080, timeout=10)
    c.putrequest("GET", target, skip_accept_encoding=True)
    c.putheader("X-SP19-Marker", m)
    c.endheaders()
    resp = c.getresponse(); body = resp.read()[:300]
    return m, resp.status, body
if sys.argv[2] == "--poll":
    want, target = sys.argv[3], sys.argv[4]
    t0 = time.time(); last = None
    while time.time() - t0 < 120:
        m, status, _ = one(target)
        time.sleep(0.1)
        rec = next((r for r in records(start) if any(h[1] == m for h in r["headers"])), None)
        last = rec and rec["target"]
        if last and last.endswith(want):
            break
        time.sleep(0.25)
    print(json.dumps({"poll": target, "want": want, "seen": last, "elapsed_s": round(time.time() - t0, 2)}))
    sys.exit(0)
sent = []
for target in sys.argv[2:]:
    m, status, body = one(target)
    sent.append((target, m, status, body))
time.sleep(0.5)
recs = records(start)
for target, m, status, body in sent:
    rec = next((r for r in recs if any(h[0].lower() == "x-sp19-marker" and h[1] == m for h in r["headers"])), None)
    out = {"sent": target, "status": status}
    if rec:
        out.update(received=rec["target"], sni=rec["sni"],
                   hdrs={h[0]: h[1] for h in rec["headers"] if h[0].lower() in ("x-api-key", "host", "authorization")})
    else:
        out["body"] = body.decode("utf-8", "replace")
    print(json.dumps(out, ensure_ascii=False))

