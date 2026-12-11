import { api, getCurrentUser, login, logout, type CurrentUser } from "@lago-morph/prototype-framework/client";
import type { Group } from "../shared/model";
import type { DataResult, SimState } from "../shared/types";
import { box, button, el, errorView, link } from "./dom";
import { detailPage, listPage, type Shell } from "./pages";
import { KIND_LABELS, NAV_KINDS, findById, hrefList, loadState, ofKind, parseRoute, type AppState } from "./state";
import { initTheme, themeSwitch } from "./theme";

const BANNER = "Prototype — simulated data only; nothing is deployed and credential values are fake.";

let notice: HTMLElement | null = null;
let renderCount = 0;

function footer(): HTMLElement {
  return el("footer", BANNER, "banner");
}

/** The anonymous screen: a short explanation and the sign-in button. */
function signInScreen(root: HTMLElement): void {
  const params = new URLSearchParams(window.location.search);
  const card = box(
    "section",
    "card signin",
    el("h1", "Agent Developer Console (simulated)"),
    el("p", "This prototype simulates the console for configuring Workers, Prompts, Models, Connections, Endpoints, GitRepositories and Credentials. Sign in to use it."),
    button("Sign in with Cloudflare", () => login(), "primary"),
  );
  if (params.get("authError") !== null) {
    const id = params.get("requestId");
    card.append(el("p", `Sign-in failed${id === null ? "" : ` (request ${id})`}. Try again.`, "error"));
  }
  root.replaceChildren(box("div", "signin-top", themeSwitch()), el("p", BANNER, "banner"), card, footer());
}

/** Runs a header action, then reloads the data and re-renders (on `hash` when given). */
function runAction(root: HTMLElement, user: CurrentUser, action: () => Promise<unknown>, done: string, hash?: string): void {
  action()
    .then(() => {
      notice = el("p", done, "flash");
      if (hash !== undefined && window.location.hash !== hash) window.location.hash = hash;
      else void render(root, user);
    })
    .catch((error: unknown) => {
      notice = errorView(error);
      void render(root, user);
    });
}

/** The list of the kind currently shown (objects may be gone after clearing or reloading data). */
const listHash = (): string => hrefList(parseRoute(window.location.hash).kind);

/** The header on every screen: simulated group, switch, data buttons, identity. */
function header(root: HTMLElement, user: CurrentUser, group: Group): HTMLElement {
  const other: Group = group === "admin" ? "user" : "admin";
  const sim = box(
    "div",
    "sim",
    el("div", `Simulating group: ${group}`, "sim-label"),
    box(
      "div",
      "sim-buttons",
      button(`Switch to ${other}`, () => runAction(root, user, () => api<SimState>("/state", { method: "PUT", body: { group: other } }), `Now simulating group: ${other}.`), "primary"),
      button("Clear database", () => {
        if (!window.confirm("Clear the database? Every console object and Credential value is removed.")) return;
        runAction(root, user, () => api<DataResult>("/data/clear", { method: "POST" }), "Database cleared.", listHash());
      }),
      button("Load test data", () => {
        if (!window.confirm("Load the test data? Every current console object is replaced.")) return;
        runAction(root, user, () => api<DataResult>("/data/load-test", { method: "POST" }), "Test data loaded.", listHash());
      }),
    ),
  );
  const who = user.level === "anonymous" ? "" : `Signed in as ${user.displayName ?? user.id}${user.displayName === null ? "" : ` (${user.id})`}`;
  const account = box(
    "div",
    "account",
    themeSwitch(),
    " ",
    el("span", who, "muted"),
    " ",
    button("Sign out", () => {
      void logout().then(() => window.location.reload());
    }, "small"),
  );
  return box("header", "top", sim, box("div", "brand", el("strong", "Agent Developer Console"), el("span", " (simulated)", "muted")), account);
}

function nav(state: AppState, current: string): HTMLElement {
  const n = el("nav", "", "side");
  for (const kind of NAV_KINDS) {
    const a = link("", hrefList(kind), kind === current ? "active" : "");
    const count = ofKind(state.objects, kind).length;
    a.setAttribute("aria-label", `${KIND_LABELS[kind]} (${count})`);
    if (kind === current) a.setAttribute("aria-current", "page");
    a.append(el("span", KIND_LABELS[kind]), el("span", String(count), "count"));
    n.append(a);
  }
  return n;
}

async function render(root: HTMLElement, user: CurrentUser): Promise<void> {
  const mine = ++renderCount;
  let state: AppState;
  try {
    state = await loadState();
  } catch (error) {
    if (mine !== renderCount) return;
    root.replaceChildren(box("div", "content", errorView(error), button("Retry", () => void render(root, user))), footer());
    return;
  }
  if (mine !== renderCount) return;
  const route = parseRoute(window.location.hash);
  const shell: Shell = {
    state,
    go: (hash, message) => {
      notice = message === undefined ? null : el("p", message, "flash");
      if (window.location.hash === hash) void render(root, user);
      else window.location.hash = hash;
    },
  };
  let content: HTMLElement;
  if (route.isNew) content = detailPage(shell, route.kind, null);
  else if (route.id !== null) {
    const obj = findById(state.objects, route.id);
    content = obj === undefined || obj.kind !== route.kind ? box("div", "", el("p", `No ${route.kind} with id ${route.id}.`, "notice"), link(`← ${KIND_LABELS[route.kind]}`, hrefList(route.kind))) : detailPage(shell, route.kind, obj);
  } else content = listPage(shell, route.kind);

  const main = box("main", "content");
  if (notice !== null) main.append(notice);
  notice = null;
  main.append(content);
  root.replaceChildren(header(root, user, state.group), box("div", "layout", nav(state, route.kind), main), footer());
}

async function start(root: HTMLElement): Promise<void> {
  const user = await getCurrentUser();
  if (user.level === "anonymous") {
    signInScreen(root);
    return;
  }
  window.addEventListener("hashchange", () => void render(root, user));
  await render(root, user);
}

initTheme();
const root = document.querySelector<HTMLElement>("#app");
if (root !== null) {
  void start(root).catch((error: unknown) => {
    root.replaceChildren(errorView(error), footer());
  });
}
