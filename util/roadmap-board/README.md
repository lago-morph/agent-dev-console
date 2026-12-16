# Roadmap board

A single-page drag-and-drop board at **`https://roadmap.shareplay.com`** for deciding which ideas
go in which release, instead of post-it notes (bead adc-2w4.1). Only the owner uses it, on request;
nothing runs while it is down.

* **Rectangles**: the open release epics (label `release` and `v0.N`, in version order), then the
  fixed rectangles Backlog (epic label `backlog`), Possible future development (`future`) and
  todo (`todo`).
* **Cards**: the open children of those epics, except the release consistency-check and tag
  beads (they stay with their release). Sorted by bead id; the order means nothing.
* **What you can do**: drag a card to another rectangle; toggle `tentative` (the badge on the
  card); click a card to read its description (read-only); insert a release before, between or
  after the numbered releases (`+ insert release here`); type a release's descriptive name.
  Versions are positional: inserting a release renumbers the later ones, and each keeps its
  cards. Nothing can be deleted; the fixed rectangles cannot be renamed.
* **Save** writes your decisions to `~/.local/state/roadmap-board/saved.json` on the host (each
  Save replaces the last one). Leaving without saving writes nothing. Only your changes are
  recorded: cards you moved or toggled, and the list of releases.

A release's descriptive name is stored in its epic title after the version:
`Release 0.3 (roadmap): events and RBAC`.

## Files

| File | What |
| --- | --- |
| `board.html` | the page (one file, no build step, no dependencies) |
| `server.py` | the server (Python standard library): `GET /` the page, `GET /data` the snapshot, `POST /save`, and "Sign in with Cloudflare" |
| `snapshot` | prints the board's input JSON from `bd` |
| `apply` | applies the saved decisions to the beads (`--dry-run` prints the `bd` commands) |
| `setup` | one-time Cloudflare setup: tunnel route, DNS record, OAuth client |
| `up`, `down` | start and stop the board |
| `board-test.mjs` | headless test of the page (Chromium over the DevTools protocol, no npm packages) |
| `common.py` | release parsing shared by `snapshot` and `apply` |

## How it is reached

```
browser -> Cloudflare (roadmap.shareplay.com) -> tunnel agent-dev-console-mvp -> cloudflared pods
        in kind-agent-dev-console-mvp -> http://172.18.0.1:8790 (the host, on the kind network's gateway)
```

The server listens only on `172.18.0.1`, the host's address on the docker network `kind`; not
on `0.0.0.0`, and not on the WSL VM's own address. While it is down, Cloudflare answers 502.
Sign-in is "Sign in with Cloudflare" with the private OAuth client `adc-roadmap-board` (members
of the owner's Cloudflare account only, like the console and `util/debuglog`); the server lets
in only the subjects in `ROADMAP_ALLOW_SUBS`, by default the console's admins
(`auth.adminSubjects` in `charts/adc/ci/values-mvp.yaml`: the owner). A refused sign-in logs its
subject in `journalctl --user -u roadmap-board`.

## Use

```sh
util/roadmap-board/setup        # once (idempotent): tunnel route, DNS record, OAuth client
util/roadmap-board/up           # snapshot the beads, start the systemd user unit roadmap-board
# the owner opens https://roadmap.shareplay.com, signs in, arranges the cards, presses Save
util/roadmap-board/down         # stop it
util/roadmap-board/apply --dry-run   # read the plan
util/roadmap-board/apply [--actor NAME]
docs/tools/roadmap.sh > docs/roadmap.md   # then commit in a PR
```

`setup` needs `~/.secrets/cloudflare` (tunnel, DNS and OAuth client rights) and writes the OAuth
client's id and secret to `~/.secrets/agent-dev-console-mvp/roadmap-board-oauth.json` (mode 600);
it prints no secret. The tunnel route is also part of `platform/tunnel/settings.sh`, so
`platform/tunnel/install.sh` keeps it.

`apply`, in this order:

1. creates each new release: epic `Release 0.N (roadmap)[: name]` with the labels `release`,
   `v0.N`, and its child `Release 0.N consistency and completeness check` (the adc-eye.5
   pattern, created with `--no-inherit-labels` so it does not get `release`/`v0.N`);
2. renumbers and renames the existing release epics (title and `v0.N` label), and renumbers
   their consistency-check and tag beads (title, and "Last bead of 0.N" in the check's
   description); a name you did not change keeps the name the beads have now;
3. moves the cards (`bd update <id> --parent <epic>`);
4. toggles `tentative`.

It stops without changing anything when the open release epics differ from the ones the board
was built from (bring the board up again), or when the versions are not consecutive. After a real
run it renames the saved file to `saved-applied-<time>.json`, so it is not applied twice.

## Test

```sh
node util/roadmap-board/board-test.mjs   # drag-and-drop, insert, rename, tentative, Save, saved JSON
```
