// Debug log Worker (deploy/debuglog/README.md). One file, no dependencies.
//   /write  any method, "Authorization: Bearer <WRITE_TOKEN>": records the request.
//   /read   signed in: every recorded request, oldest first.
//   /clear  signed in, POST (the button on /read and /clear): deletes every entry.
//   /token  signed in: the bearer token for /write, with a copy button.
// Sign-in is "Sign in with Cloudflare" (OIDC code flow at https://dash.cloudflare.com) with a
// private OAuth client: only members of the owner's Cloudflare account can sign in.
// Bindings: DB (D1), CLIENT_ID (text); secrets WRITE_TOKEN, SESSION_KEY, OAUTH_CLIENT_SECRET.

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
      case "/auth/callback": return callback(req, env, url);
    }
    const page = { "/read": read, "/clear": clear, "/token": token }[url.pathname];
    if (!page) return new Response("not found\n", { status: 404 });
    if (!(await session(req, env))) return login(env, url);
    return page(req, env);
  },
};

// ---------------------------------------------------------------- /write

async function write(req, env) {
  const m = /^Bearer (.+)$/.exec(req.headers.get("authorization") ?? "");
  if (!m || !(await equal(m[1], env.WRITE_TOKEN))) {
    return new Response("unauthorized\n", { status: 401, headers: { "www-authenticate": "Bearer" } });
  }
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
    body: await req.text(),
  };
  const r = await env.DB.prepare("INSERT INTO entries (entry) VALUES (?)").bind(JSON.stringify(entry)).run();
  return Response.json({ ok: true, id: r.meta.last_row_id });
}

// ---------------------------------------------------------------- pages

async function read(req, env) {
  const { results } = await env.DB.prepare("SELECT id, entry FROM entries ORDER BY id").all();
  const items = results.map((r) =>
    `<h3>#${r.id}</h3><pre>${esc(JSON.stringify(JSON.parse(r.entry), null, 2))}</pre>`).join("");
  return html("Debug log", `<p>${results.length} entries. <a href="/token">Token</a></p>${clearForm}${items}`);
}

async function clear(req, env) {
  if (req.method !== "POST") return html("Clear the debug log", clearForm);
  await env.DB.prepare("DELETE FROM entries").run();
  return Response.redirect(new URL("/read", req.url).href, 303);
}

async function token(req, env) {
  return html("Debug log token", `<p>Bearer token for <code>/write</code>:</p>
<p><input id="t" readonly size="70" value="${esc(env.WRITE_TOKEN)}"> <button id="c">Copy</button></p>
<script>document.getElementById("c").onclick=()=>navigator.clipboard.writeText(document.getElementById("t").value)</script>`);
}

const clearForm = `<form method="post" action="/clear"><button>Clear the log</button></form>`;

function html(title, body) {
  return new Response(`<!doctype html><meta charset="utf-8"><title>${title}</title>
<style>body{font-family:sans-serif;margin:2em}pre{background:#f4f4f4;padding:1em;overflow:auto}</style>
<h1>${title}</h1>${body}`, { headers: { "content-type": "text/html; charset=utf-8", "cache-control": "no-store" } });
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
    scope: "openid", state, nonce, code_challenge: await s256(verifier), code_challenge_method: "S256",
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
