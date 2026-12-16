# util

Owner utilities that are not part of the console product and do not affect the main
development flow (tracked in the beads epic `todo`).

| Directory | What |
| --- | --- |
| [`debuglog/`](debuglog/README.md) | Debug log Worker: a very simple, temporary Cloudflare Worker at `debug.shareplay.com` that records requests for debugging Connections. To be replaced by the testing facilities of releases 0.2 and 0.3. |
| [`roadmap-board/`](roadmap-board/README.md) | Roadmap board at `roadmap.shareplay.com`: a drag-and-drop page for arranging idea beads into releases. Runs on the host only on request (`up`, `down`); `apply` writes the saved decisions to the beads. |
