// Debug log Worker (deploy/debuglog/README.md). One file, no dependencies.
//   /       redirects to /read.
//   /write  any method, "Authorization: Bearer <WRITE_TOKEN>": records the request.
//   /write-hook  any method, Standard Webhooks v1 signature (webhook-id, webhook-timestamp,
//           webhook-signature "v1,<base64 HMAC-SHA256(key, id.timestamp.body)>", WEBHOOK_SECRET
//           "whsec_<base64 key>"), as pkg/inbound/webhook/hmac.go (no timestamp tolerance): records it.
//   /read   signed in: every recorded request, oldest first; POST (Clear in the sidebar) deletes them.
//   /token  signed in: the bearer token and the webhook secret, with copy buttons.
// Sign-in is "Sign in with Cloudflare" (OIDC code flow at https://dash.cloudflare.com) with a
// private OAuth client: only members of the owner's Cloudflare account can sign in.
// Bindings: DB (D1), CLIENT_ID (text); secrets WRITE_TOKEN, WEBHOOK_SECRET, SESSION_KEY, OAUTH_CLIENT_SECRET.

const ISSUER = "https://dash.cloudflare.com";
const SESSION_COOKIE = "dl_session";
const LOGIN_COOKIE = "dl_login";
const SESSION_SECONDS = 12 * 3600;
const LOGIN_SECONDS = 600;
const enc = new TextEncoder();

export default {
  async fetch(req, env) {
    const url = new URL(req.url);
    switch (url.pathname) {
      case "/write": return write(req, env);
      case "/write-hook": return writeHook(req, env);
      case "/": return Response.redirect(`${url.origin}/read`, 302);
      case "/auth/callback": return callback(req, env, url);
    }
    const page = { "/read": read, "/token": token }[url.pathname];
    if (!page) return new Response("not found\n", { status: 404 });
    if (!(await session(req, env))) return login(env, url);
    return page(req, env);
  },
};

// ---------------------------------------------------------------- /write

async function write(req, env) {
  const m = /^Bearer +(.+)$/i.exec(req.headers.get("authorization") ?? "");
  if (!m || !(await equal(m[1], env.WRITE_TOKEN))) {
    return new Response("unauthorized\n", { status: 401, headers: { "www-authenticate": "Bearer" } });
  }
  return record(req, env, await req.text());
}

async function writeHook(req, env) {
  const body = new Uint8Array(await req.arrayBuffer());
  const id = req.headers.get("webhook-id"), ts = req.headers.get("webhook-timestamp");
  const sigs = (req.headers.get("webhook-signature") ?? "").split(" ")
    .filter((s) => s.startsWith("v1,")).map((s) => s.slice(3));
  let ok = false;
  if (id && ts && sigs.length && env.WEBHOOK_SECRET?.startsWith("whsec_")) {
    const k = await crypto.subtle.importKey("raw", b64Bytes(env.WEBHOOK_SECRET.slice(6)),
      { name: "HMAC", hash: "SHA-256" }, false, ["verify"]);
    const signed = new Uint8Array([...enc.encode(`${id}.${ts}.`), ...body]);
    for (const sig of sigs) {
      let raw;
      try { raw = b64Bytes(sig); } catch { continue; }
      if (await crypto.subtle.verify("HMAC", k, raw, signed)) { ok = true; break; }
    }
  }
  if (!ok) return new Response("unauthorized\n", { status: 401 });
  return record(req, env, new TextDecoder().decode(body));
}

async function record(req, env, body) {
  const headers = {};
  for (const [k, v] of req.headers) headers[k] = k === "authorization" ? "Bearer REDACTED" : v;
  const cf = req.cf ?? {};
  const entry = {
    time: new Date().toISOString(),
    method: req.method,
    url: req.url,
    source: {
      ip: req.headers.get("cf-connecting-ip"),
      country: cf.country, region: cf.region, city: cf.city,
      asn: cf.asn, asOrganization: cf.asOrganization, colo: cf.colo,
      httpProtocol: cf.httpProtocol, tlsVersion: cf.tlsVersion,
    },
    headers,
    body,
  };
  const r = await env.DB.prepare("INSERT INTO entries (entry) VALUES (?)").bind(JSON.stringify(entry)).run();
  return Response.json({ ok: true, id: r.meta.last_row_id });
}

// ---------------------------------------------------------------- pages

async function read(req, env) {
  if (req.method === "POST") {
    await env.DB.prepare("DELETE FROM entries").run();
    return Response.redirect(req.url, 303);
  }
  const { results } = await env.DB.prepare("SELECT id, entry FROM entries ORDER BY id DESC").all();
  const items = results.map((r) => {
    const e = JSON.parse(r.entry);
    const path = new URL(e.url).pathname;
    return `<details class="entry"><summary><b>#${r.id}</b> <span class="m">${esc(e.method)}</span>
<code>${esc(path)}</code> <span class="dim">${esc(e.time)} &middot; ${esc(e.source?.ip ?? "")}</span></summary>
<pre>${esc(JSON.stringify(e, null, 2))}</pre></details>`;
  }).join("");
  return html("/read", "Debug log", `<p class="dim">${results.length} entries, newest first.</p>${items}`);
}

async function token(req, env) {
  const field = (id, label, value) => `<h2>${label}</h2>
<div class="copy"><input id="${id}" readonly value="${esc(value)}"><button data-copy="${id}">Copy</button></div>`;
  return html("/token", "Token", field("t", "Bearer token for <code>/write</code>", env.WRITE_TOKEN) +
    field("w", "Webhook secret for <code>/write-hook</code> (Standard Webhooks)", env.WEBHOOK_SECRET) +
    `<script>for (const b of document.querySelectorAll("[data-copy]"))
b.onclick = () => navigator.clipboard.writeText(document.getElementById(b.dataset.copy).value)
  .then(() => { b.textContent = "Copied"; setTimeout(() => b.textContent = "Copy", 1500); });</script>`);
}

// Page layout: sidebar menu (Read, Clear, Token) and the page's content. Clear posts to /read.
function html(active, title, body) {
  const link = (href, label) => `<a href="${href}"${href === active ? ' class="on"' : ""}>${label}</a>`;
  return new Response(`<!doctype html><html lang="en"><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1"><title>${title} - debug log</title>
<style>
:root{--bg:#fff;--fg:#1f2328;--dim:#6b7280;--line:#d0d7de;--code:#f6f8fa;--nav:#1f2937;--navfg:#e5e7eb;--hover:#374151;--on:#111827;color-scheme:light}
:root[data-theme=dark]{--bg:#0d1117;--fg:#e6edf3;--dim:#8b949e;--line:#30363d;--code:#161b22;--nav:#010409;--navfg:#c9d1d9;--hover:#21262d;--on:#161b22;color-scheme:dark}
*{box-sizing:border-box}body{margin:0;font:15px/1.45 system-ui,sans-serif;color:var(--fg);background:var(--bg);display:flex;min-height:100vh}
nav{width:200px;flex:none;background:var(--nav);color:var(--navfg);padding:1.2em 0;display:flex;flex-direction:column}
nav .brand{font-weight:600;padding:0 1.2em 1em;color:#fff}
nav a,nav button{display:block;width:100%;text-align:left;padding:.55em 1.2em;color:inherit;text-decoration:none;
 background:none;border:0;font:inherit;cursor:pointer}
nav a:hover,nav button:hover{background:var(--hover)}nav a.on{background:var(--on);color:#fff;font-weight:600}
nav #theme{margin-top:auto;color:var(--dim)}
main{flex:1;padding:1.5em 2em;min-width:0}h1{margin-top:0}h2{font-size:1em;margin:1.5em 0 .4em}
.dim{color:var(--dim)}.m{font-weight:600}
.entry{border:1px solid var(--line);border-radius:6px;margin:.5em 0}.entry summary{padding:.5em .8em;cursor:pointer}
.entry pre{margin:0;padding:.8em;background:var(--code);overflow:auto;border-top:1px solid var(--line)}
.copy{display:flex;gap:.5em;max-width:46em}.copy input{flex:1;font:13px monospace;padding:.45em}
.copy button{padding:.45em 1em}
</style>
<script>document.documentElement.dataset.theme = localStorage.theme ||
  (matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light");</script>
<nav><div class="brand">Debug log</div>${link("/read", "Read")}
<form method="post" action="/read" onsubmit="return confirm('Delete every entry?')"><button>Clear</button></form>
${link("/token", "Token")}
<button id="theme"></button></nav>
<main><h1>${title}</h1>${body}</main>
<script>{const t = document.getElementById("theme"), h = document.documentElement;
const show = () => t.textContent = h.dataset.theme === "dark" ? "\u2600 Light mode" : "\u263E Dark mode";
t.onclick = () => { h.dataset.theme = localStorage.theme = h.dataset.theme === "dark" ? "light" : "dark"; show(); }; show();}</script></html>`, { headers: { "content-type": "text/html; charset=utf-8", "cache-control": "no-store" } });
}

function esc(s) {
  return String(s).replace(/[&<>"']/g, (c) => `&#${c.charCodeAt(0)};`);
}

// ---------------------------------------------------------------- sign-in

async function login(env, url) {
  const state = rand(), nonce = rand(), verifier = rand();
  const meta = await discovery();
  const auth = new URL(meta.authorization_endpoint);
  auth.search = new URLSearchParams({
    response_type: "code", client_id: env.CLIENT_ID, redirect_uri: `${url.origin}/auth/callback`,
    scope: "openid user-details.read", state, nonce, code_challenge: await s256(verifier), code_challenge_method: "S256",
  });
  const value = await sign(env, JSON.stringify({ state, nonce, verifier, back: url.pathname,
    exp: now() + LOGIN_SECONDS }));
  return redirect(auth.href, cookie(LOGIN_COOKIE, value, LOGIN_SECONDS));
}

async function callback(req, env, url) {
  const ls = JSON.parse((await verify(env, getCookie(req, LOGIN_COOKIE))) ?? "null");
  if (!ls || ls.exp < now() || url.searchParams.get("state") !== ls.state || !url.searchParams.get("code")) {
    return new Response("sign-in failed: start again at /read\n", { status: 400 });
  }
  const meta = await discovery();
  const res = await fetch(meta.token_endpoint, {
    method: "POST",
    headers: {
      "content-type": "application/x-www-form-urlencoded",
      authorization: `Basic ${btoa(`${encodeURIComponent(env.CLIENT_ID)}:${encodeURIComponent(env.OAUTH_CLIENT_SECRET)}`)}`,
    },
    body: new URLSearchParams({ grant_type: "authorization_code", code: url.searchParams.get("code"),
      redirect_uri: `${url.origin}/auth/callback`, code_verifier: ls.verifier }),
  });
  const tok = res.ok ? await res.json() : {};
  // The ID token comes straight from the token endpoint over TLS (OIDC Core 3.1.3.7), so its
  // claims are checked but its signature is not.
  const claims = tok.id_token ? JSON.parse(b64urlDecode(tok.id_token.split(".")[1] ?? "")) : {};
  const aud = [].concat(claims.aud ?? []);
  if (claims.iss !== ISSUER || !aud.includes(env.CLIENT_ID) || !(claims.exp > now()) ||
      claims.nonce !== ls.nonce || !claims.sub) {
    return new Response("sign-in failed: start again at /read\n", { status: 403 });
  }
  const value = await sign(env, JSON.stringify({ sub: claims.sub, exp: now() + SESSION_SECONDS }));
  return redirect(ls.back, cookie(SESSION_COOKIE, value, SESSION_SECONDS), cookie(LOGIN_COOKIE, "", 0));
}

async function session(req, env) {
  const s = JSON.parse((await verify(env, getCookie(req, SESSION_COOKIE))) ?? "null");
  return s && s.exp > now() ? s : null;
}

async function discovery() {
  const res = await fetch(`${ISSUER}/.well-known/openid-configuration`);
  if (!res.ok) throw new Error(`OIDC discovery: ${res.status}`);
  return res.json();
}

// ---------------------------------------------------------------- helpers

// Cookie value: base64url(payload) "." base64url(HMAC-SHA-256(SESSION_KEY, payload)).
async function sign(env, payload) {
  const p = b64url(enc.encode(payload));
  return `${p}.${b64url(await crypto.subtle.sign("HMAC", await key(env), enc.encode(p)))}`;
}

async function verify(env, value) {
  const [p, mac] = (value ?? "").split(".");
  if (!p || !mac) return null;
  let sig;
  try { sig = b64urlBytes(mac); } catch { return null; }
  return (await crypto.subtle.verify("HMAC", await key(env), sig, enc.encode(p))) ? b64urlDecode(p) : null;
}

function key(env) {
  return crypto.subtle.importKey("raw", enc.encode(env.SESSION_KEY), { name: "HMAC", hash: "SHA-256" }, false, ["sign", "verify"]);
}

async function equal(a, b) {
  const [x, y] = await Promise.all([a, b].map((s) => crypto.subtle.digest("SHA-256", enc.encode(s ?? ""))));
  return typeof b === "string" && b.length > 0 && crypto.subtle.timingSafeEqual(x, y);
}

async function s256(v) { return b64url(await crypto.subtle.digest("SHA-256", enc.encode(v))); }
function rand() { return b64url(crypto.getRandomValues(new Uint8Array(32))); }
function now() { return Math.floor(Date.now() / 1000); }

function b64url(buf) {
  return btoa(String.fromCharCode(...new Uint8Array(buf))).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}
function b64Bytes(s) { return Uint8Array.from(atob(s), (c) => c.charCodeAt(0)); }
function b64urlBytes(s) {
  return Uint8Array.from(atob(s.replace(/-/g, "+").replace(/_/g, "/")), (c) => c.charCodeAt(0));
}
function b64urlDecode(s) { return new TextDecoder().decode(b64urlBytes(s)); }

function getCookie(req, name) {
  for (const part of (req.headers.get("cookie") ?? "").split(/;\s*/)) {
    const i = part.indexOf("=");
    if (part.slice(0, i) === name) return part.slice(i + 1);
  }
  return null;
}

function cookie(name, value, maxAge) {
  return `${name}=${value}; Path=/; Max-Age=${maxAge}; HttpOnly; Secure; SameSite=Lax`;
}

function redirect(location, ...cookies) {
  const h = new Headers({ location, "cache-control": "no-store" });
  for (const c of cookies) h.append("set-cookie", c);
  return new Response(null, { status: 302, headers: h });
}
