# adc-pyt.11 / .12 / .13 — Worker reference pickers, Connection description helper, Endpoint credential copy (docs/00 §27)

1. ACCEPTED: "searchable" Add drop-down. Options: a native `<select>` (browser type-ahead
   finds an object by its first letters) or a text-filter combobox. Chose the native select:
   no new widget, keyboard and screen-reader behaviour for free. If a free-text filter is
   wanted, only `web/src/components/Picker.tsx` changes (small).
2. ACCEPTED: an attached reference whose object no longer exists (or is not in the list) is
   still listed with a "not found" badge, so it can be removed; before, it was invisible.
3. ACCEPTED: the copy button calls `navigator.clipboard.writeText` after the value:display
   call returns. Works in Chromium and Firefox; Safari may refuse a clipboard write after an
   await. Switching to `ClipboardItem` with a promise is a small change in `EndpointForm.tsx`.
4. ACCEPTED: on an Endpoint the user may not edit (adminEdit) the whole form is a disabled
   fieldset, so the copy button is disabled there too, even if the user may display the
   Credential's value (such a user can still use Display on the Credential page).
5. ACCEPTED: multi-line Connection descriptions already render correctly in the prompt
   (`pkg/prompt` `inert` indents every further line inside the "- <name>: …" entry); no renderer
   change. The GitRepository description is not rendered by `pkg/prompt`, so no helper text there.
