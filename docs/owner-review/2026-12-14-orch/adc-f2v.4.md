# adc-f2v.4 — Worker session viewer (docs/00 §29; docs/02 FR-242, FR-243, UI-56)

1. OWNER (decided 2026-12-15, docs/00 §29 item 2): the session list is visible to anyone who can
   view the Worker; a transcript and the JSONL download only to users who can edit it (FR-014).
   This replaces the first proposal "anyone who can view the Worker can view its sessions".
   Security note: the console reads the sessions of every Endpoint principal with a JWT it mints
   itself (item 4), so the console, not kagent, is what keeps one user from reading another
   Worker's transcripts.
2. ACCEPTED: The list carries no first-message excerpt for anyone (the excerpt is conversation
   content; omitting it for everyone is simpler than per-role list shapes). If wanted for editors
   later: one optional field in the list response and one UI column.
3. ACCEPTED: How the console reads kagent's sessions. kagent v1.1.0-beta1 offers the gRPC
   SessionService (needs kagent's Go module and its protobuf stubs) and the A2A 1.0 JSON-RPC
   `ListTasks` on `/agents/<ns>/<agent>` of the controller (:8083), which returns every task of a
   session (`contextId`) with its history, artifacts and kagent's timeline metadata
   (`kagent.dev/a2a/timeline-position`, `kagent.dev/a2a/task-created-at`, `part-type`
   function_call/function_response). Chosen: `ListTasks` (plain JSON, no new Go dependency; the
   same API kagent's own UI uses for a transcript). Started = earliest task-created-at, last
   activity = latest status/timeline time. Rework if the SessionService is wanted: the
   kagent reader only (pkg/runtime/kagent/sessions).
4. ACCEPTED: Principals read. kagent keeps sessions private to (iss, sub); endpoint calls run as
   iss=adc-inbound-proxy, sub=endpoint:<e>. The reader asks as every Endpoint of the tree (not
   only the Worker's current subscriptions, so sessions survive an unsubscription), for each
   Runtime Agent of the Worker. The JWT is signed HS256 with a random key made per console
   process (kagent does not verify signatures, SP-05); no real secret is used. Sessions started
   by other principals (e.g. a kagent UI user) are not shown.
5. ACCEPTED: The JSONL download is one line per A2A Task exactly as kagent returned it
   (history, artifacts, status, metadata), in task order: the runtime's complete record, nothing
   re-shaped. Rework if a per-event format is wanted: the kagent reader's JSONL builder.
6. ACCEPTED (adc-f2v.4.3): The console finds kagent's controller at the existing chart values
   `runtime.kagent.a2aHost` / `a2aPort` (`http://<a2aHost>:<a2aPort>`, default
   `http://kagent-controller.kagent.svc.cluster.local:8083`), not a new `controllerUrl` value:
   it is the same Service, and `a2aBaseURL` was withdrawn on 2026-12-10 in favour of these two
   keys. Rework if a separate value is wanted: one config field and one chart key.
7. ACCEPTED (adc-f2v.4.3): API shape. `GET /api/v1/workers/{name}/sessions` (`WorkerSessionList`)
   and `GET /api/v1/workers/{name}/sessions/{sessionId}` (`WorkerSession`; `?format=jsonl` returns
   `application/jsonl` with `Content-Disposition: attachment; filename="<worker>-<id>.jsonl"`).
   The edit decision is `AuthorizeChange(principal, worker, worker)` (an unchanged update: only
   adminEdit can deny) and comes before the runtime is asked, so a 403 never says whether a
   session exists. The runtime down is 503 `internal` (no new Problem code). The list carries no
   "may open" field: the UI uses the Worker's `allowedActions.update` and `denialHints`.
