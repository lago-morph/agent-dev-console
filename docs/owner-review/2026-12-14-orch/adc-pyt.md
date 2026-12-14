# C6 Console UI (adc-pyt): provisional decisions, 2026-12-14

The owner was away and asked for decisions without waiting. Each item gives the question,
the options, the choice, why, and what changes (with the rework cost) if the owner picks
another option.

**BLOCKING-CANDIDATES: none.** Every item is local to `web/**`.

## adc-pyt.1 shell

1. **UI component test tool.** `docs/10` §2 names Playwright Component Testing (Chromium) with
   MSW mocks and Vitest for hooks, in a path-triggered stage.
   Options: (a) Playwright CT in a separate stage; (b) Vitest + jsdom + Testing Library with
   MSW mocks, in the PR gate's `make test`.
   Choice: (b). MSW 3.0.10 (handlers typed with the generated OpenAPI types; unhandled requests
   fail the test), jsdom 31.3.0, @testing-library/react 16.3.3, user-event 14.6.15, all pinned
   exactly in `web/package.json`. Why: no browser download in CI, the whole web suite runs in a
   few seconds inside the 5-minute PR gate, and the orchestrator brief asks for Vitest.
   Lost: real layout checks (IT-UI-01 "bounding boxes" is checked by DOM order instead);
   layout stays on the manual checklist (`10` §7).
   If the owner wants (a): add Playwright CT and a workflow stage; the MSW handlers and
   fixtures in `web/src/test/` are reused. Cost: about a day.

2. **Not signed in.** `04` §3.1 says a 401 redirects to login; UI-54 asks for the dark-mode
   switch on "console screens shown before sign-in", and the prototype has a sign-in screen.
   Choice: a 401 from `/api/v1/me` shows a sign-in screen (dark-mode switch, a "Sign in" link
   to `auth/login`); sign out (`POST /auth/logout`) returns to that screen. No automatic
   redirect. If the owner wants the redirect: one line in `web/src/App.tsx` (UI-54 then only
   applies to the IdP pages, which the console does not render). Cost: minutes.

3. **Routing.** Options: path routes (needs a server-side fallback to `index.html` under
   `<externalPath>/`) or hash routes. Choice: hash routes `#/<Kind>`, `#/<Kind>/<name>`,
   `#/new/<Kind>` (create sits outside the kind segment so an object named `new` stays
   reachable); no router dependency. The build uses relative asset URLs (`base: './'`) and API
   calls are relative to the page, so the SPA works under any `externalPath`. Cost to change:
   an hour.

4. **Typed API client.** `openapi-fetch` 0.17.0 (runtime dependency, pinned) over
   `web/src/api/schema.gen.ts`. Cost to drop: a few hours (a hand-written fetch wrapper).

5. **Dark mode before first render.** An inline `<script>` in `index.html` sets
   `data-theme` from `localStorage` key `adc-theme` or `prefers-color-scheme`. If the console
   server adds a Content-Security-Policy without `'unsafe-inline'`, the script's hash must be
   allowed (C5). Cost: minutes.

6. **List columns.** UI-2 names name, description and flags; the reviewed prototype also shows
   a kind-specific "Details" column and a "Used by" count (04 §3.1 asks for the count on the
   Endpoint list). Choice: the prototype's five columns for every kind; "Used by" is
   `usedBy.count` (0 when absent). Cost to remove: minutes.

7. **API unreachable.** `04` §3.1: global banner, retry with backoff. Choice: a call without
   an answer, or a 502/503/504, shows a banner and the current page reloads after 1 s, 2 s,
   4 s ... (capped at 30 s), plus a "Retry now" button; the banner disappears on the next
   answer.

## adc-pyt.2 shared form controls

8. **Who may attach an adminConnect object.** `04` §3.1 says the UI never computes
   authorization itself (FR-005), but the API has no per-item "may connect" field: list items
   carry only their `flags`. Choice: pickers grey out an item when `flags.adminConnect` is set
   and the principal's role is `user` (FR-015), except an item already attached when the form
   was loaded (a user may keep or remove it). The server still decides on save (403
   `adminConnect`). If the owner wants the server to say it: an `allowedActions.connect` field
   in the list response (F0 OpenAPI bead) and a one-line change in
   `web/src/components/flags.ts`. Cost: small.

9. **Credential slot switching.** IT-UI-30 "switching clears the other": switching between
   "Console Credential" and "Kubernetes Secret" empties the slot; the entered values of the
   other choice are not kept for switching back. Cost to change: minutes.

## adc-pyt.3 object page frame

10. **Flags on an edit.** A write request may carry `flags`, and E11 changes them alone.
    IT-UI-02 says toggling sends `flags` on create and E11 on edit. Choice: create sends `flags`
    in the body; an edit sends the replace (E6, without `flags`) if anything else changed, then
    E11 at the commit the replace returned. Two commits when both change. If the owner prefers
    one commit: send `flags` in the E6 body. Cost: minutes.

11. **Base commit of a create form.** Every write needs `X-ADC-Base-Commit`. A create page has
    no object to read, so it reads the kind's list (E3) and uses its commit. Cost to change:
    minutes.

12. **"It holds" on the page (UI-40).** The page lists what the object holds from its own spec
    (references to console objects: Worker references, `credentialRef`s; not `secretRef`s or
    inline prompt text, which are not objects) and what uses it from E9. The server's 409
    `inUse` remains the authority. Cost to change: per kind module, minutes.

13. **Dialogs.** Delete and save confirmations use the browser's `confirm()` (as the
    prototype). Delete text: "Delete <Kind> '<name>'? Only this object is removed." plus "Its
    value is deleted as well." for a Credential; neutral about runtime objects (SP-17).
    A save with no change sends nothing and says "No changes to save.". Cost: an hour for an
    in-page dialog.

## adc-pyt.4 Prompt and Credential forms

14. **Credential type after create.** `04` §3.1 lists the type on the form "(pending A-31)"
    without saying whether it can change. Choice: as the prototype, the type is chosen on
    create and shown read-only afterwards (the value was made for that type). If the owner
    wants it editable: enable the select. Cost: minutes.

15. **Credential value on an edit.** The value field starts empty ("unchanged"); "Display"
    (shown when `allowedActions.displayValue`) fills it from E16; a typed or generated value is
    written with E13 after any spec change, at the commit of that change. The field is a plain
    text field (UI-12), not a password field. Cost to change: minutes.

## adc-pyt.5 Model form

16. **Provider-change confirmation (FR-057).** UI-19 marks it post-MVP (00 §21.7, §21.8: one
    provider). Not built: changing the provider (only possible with more than one in E45)
    resets the model and the fields to the new provider's defaults without asking. Cost to add:
    an hour.

17. **API endpoint default.** No document gives a default base URL; the prototype pre-filled
    `https://api.anthropic.com`. Choice: the field starts empty with the placeholder "host and
    path, e.g. api.anthropic.com". Cost to pre-fill: minutes (better as a Helm value in E45).

18. **Field values.** Each field is typed as text and converted on save by its definition:
    `integer` → number, `boolean` → true/false, `json` → parsed object (sent as typed text if it
    does not parse, so the server's 422 names it), `decimal`/`string`/`enum` → string. Empty
    fields are not sent; a `required` field starts with its chart default and an emptied one is
    sent with the default. Cost to change: minutes.

## adc-pyt.7 Connection and GitRepository forms

19. ACCEPTED: **Connection credential `in`.** The prototype offered header or query; the
    contract (`CredentialBinding.in`) allows `header` only. The form shows header name (default
    `Authorization`) and format (default `Bearer {{value}}`) and sends `in: header`. Cost to add
    query: minutes once the contract has it.

20. ACCEPTED: **Rule ids of new rows.** `04` §3.1 says a new row gets a fresh id and the API
    fills a missing one; IT-UI-40 expects every rule in the body as `{id, path, methods}`. The
    form gives a new row a `crypto.randomUUID()` id (matches the id pattern); stored ids are
    sent back unchanged; a stored rule without an id is sent without one. A new rule starts as
    path `/`, method GET (prototype). Cost to change: minutes.

21. ACCEPTED: **GitRepository details.** Scheme order Bearer, Basic, Custom header (`04` §3.1
    order), default Basic (prototype). The prototype's derived-egress line ("Egress: GET and POST
    to …") is not built: `04` §3.1 does not list it and says the form has no origins or rules.
    The clone directory is shown as `<gitCloneRoot>/<name>` (`<name>` until one is typed).
    Cost to change: minutes.

## adc-pyt.8 Worker form

22. ACCEPTED: **Endpoint URLs as saved.** The Worker page shows E37 for the saved Worker
    ("Endpoint URLs (as saved)"), not a live preview of unsaved picker changes; the Runtime
    Agent list in the form (ids and the FR-058 Model API note) follows the form live. The
    caller hint per mode is the A2A request form from E37 `requestForms` plus "header
    A2A-Version: 1.0"; E37 hint `WebhookInputOnly` is shown as the webhook caller hint, unknown
    hints as their raw text. Cost to change: minutes.

23. ACCEPTED: **Harness display.** The read-only harness row shows E38 `harness` and
    `harnessImage` (not `template`). Cost: minutes.

24. ACCEPTED: **Shared URL table.** The URL table with copy buttons (`web/src/forms/urls.tsx`,
    `urlRows.ts`, owned by adc-pyt.6) is created in this bead because the Worker page needs it
    first; adc-pyt.6 reuses it for the Endpoint detail.

## adc-pyt.6 Endpoint form and detail

25. ACCEPTED: **Side checkboxes (Q-51).** A new Endpoint starts with the configured
    `defaults.endpoint` side only when that side has a base URL (E2 `inbound.<side>`); a side
    without one is greyed out with the reason. A stored side that is on although its base URL
    is gone stays un-tickable but can be cleared. Cost to change: minutes.

26. ACCEPTED: **Type changes.** Changing the type clears the credential choice (the accepted
    Credential type differs). When the credential relationship is locked for the user (Admin
    relate), the type selector is locked too (prototype), since `open` would drop the
    credential. Cost: minutes.

27. ACCEPTED: **Reserved names (FR-171).** The form flags a name from E2
    `reservedEndpointNames` as typed; Save is not blocked, the API's 422 stays the authority.
    Include headers and preamble sit in a collapsed "Advanced" section (`04` §3.1), the
    external-system config URL above it. Cost: minutes.

28. ACCEPTED: **Login `returnTo` (E36, from adc-b1y.8).** The Sign in link passes
    `returnTo=<location.pathname + location.hash>` (e.g. `/#/Worker/review`), so the login
    returns to the screen it started from under hash routing. If the server resolves
    `returnTo` relative to the console's external path instead of the host, drop the pathname.
    Cost: minutes.
