# Prototype: simulated Agent Developer Console

A throwaway prototype for trying out a **simulated** console. It is a single-page app with its
data in a Cloudflare D1 database, built on `@lago-morph/prototype-framework` and signed in
with Cloudflare. It has no cluster, GitOps repository, secret store or observability. Every
object and every (fake) credential value lives in the database.

The requirements here belong only to this prototype. They do not change the design documents in
`docs/`. The object model and the permission rules are simplified readings of `docs/05` and
`docs/02`.

- `devconsole/`: the app (app name `devconsole`, production stage `prod` at
  https://dev-console.shareplay.com).
