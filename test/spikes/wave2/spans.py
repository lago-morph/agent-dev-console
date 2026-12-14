"""Prints the spans of one trace id from OTLP/JSON lines (dev collector file exporter) on stdin."""
import json, sys

tid = sys.argv[1].lower()
KEEP = ("url.path", "url.full", "url.query", "http.route", "http.path", "http.target", "server.address",
        "user.id", "gateway", "route", "route_rule", "endpoint", "http.response.status_code",
        "http.request.method", "gen_ai.operation.name", "gen_ai.conversation.id", "a2a.method",
        "adc.endpoint", "adc.side", "adc.runtime_agent", "http.url")
seen, rows = set(), []
for line in sys.stdin:
    try:
        d = json.loads(line)
    except ValueError:
        continue
    for rs in d.get("resourceSpans", []):
        svc = next((a["value"].get("stringValue") for a in rs["resource"].get("attributes", [])
                    if a["key"] == "service.name"), "?")
        for ss in rs.get("scopeSpans", []):
            for s in ss.get("spans", []):
                if s.get("traceId", "").lower() != tid or s["spanId"] in seen:
                    continue
                seen.add(s["spanId"])
                attrs = {a["key"]: list(a["value"].values())[0] for a in s.get("attributes", [])
                         if a["key"] in KEEP or a["key"].startswith("adc.")}
                rows.append((int(s.get("startTimeUnixNano", 0)), svc, s["name"], s.get("kind"),
                             s["spanId"], s.get("parentSpanId", ""), attrs))
for r in sorted(rows):
    print("%s | %s | kind=%s | span=%s parent=%s | %s" % (r[1], r[2], r[3], r[4], r[5] or "-",
                                                         json.dumps(r[6], sort_keys=True)))
print("spans: %d, services: %s" % (len(rows), sorted({r[1] for r in rows})))
