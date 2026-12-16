# adc-2w4.1 — Roadmap board

Code: `util/roadmap-board/` (README there).

1. ACCEPTED (owner 2026-12-16): sign-in. The board uses the same sign-in as the console and
   `util/debuglog`: "Sign in with Cloudflare" with a private OAuth client `adc-roadmap-board`
   (members of the account only), and the server admits only the owner's subject (the console's
   `auth.adminSubjects`). The board is down except on request.
   - ~~If you want Access instead: enable Zero Trust in the dashboard; an Access application with
     an email policy for `roadmap.shareplay.com` can then be added.~~ **Withdrawn 2026-12-16:**
     Cloudflare Access (Zero Trust) is a different product the owner does not use or want; the
     board's sign-in is the console-style "Sign in with Cloudflare" OAuth flow, as built. The
     original spec (bead adc-2w4.1) wrongly asked for Access.
2. ACCEPTED: the descriptive name lives in the epic title after the version:
   `Release 0.3 (roadmap): events and RBAC` (already the form of 0.5's title). No new field.
3. ACCEPTED: the tunnel route `roadmap.shareplay.com -> http://172.18.0.1:8790` is part of
   `platform/tunnel/settings.sh` (so `platform/tunnel/install.sh` keeps it and its smoke test
   expects it); the DNS record and the OAuth client are made by `util/roadmap-board/setup`.
4. ACCEPTED: the server listens only on `172.18.0.1` (the kind network's gateway, where the
   cloudflared pods reach the host), not on `0.0.0.0`. If the kind network is recreated with
   another subnet, `up` refuses to start and says so.
5. ACCEPTED: `apply` stops without changes when the open release epics differ from the snapshot
   (versions are positional, so a release added meanwhile would make the numbering ambiguous).

## Needs owner

- The first real sign-in at `https://roadmap.shareplay.com` (only you can sign in). Checked
  without you: the tunnel route, DNS, the redirect to Cloudflare's sign-in page, and that the
  client secret is accepted (a made-up code is refused with `invalid_grant`). Not checked: that
  Cloudflare gives this client the same subject as the console's client. If the board answers
  "not allowed", the refused subject is in `journalctl --user -u roadmap-board`; start it with
  `ROADMAP_ALLOW_SUBS=<subject> util/roadmap-board/up`.
