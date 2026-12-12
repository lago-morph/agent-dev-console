import { GIT_CLONE_ROOT } from "../../shared/config";
import { GIT_AUTH_SCHEMES, HTTP_METHODS, type EgressOrigin, type GitAuthScheme, type ObjectOf } from "../../shared/model";
import { cloneDirectory, gitEgress } from "../../shared/rules";
import { box, button, checkbox, dnsLabelInput, el, hint, httpsInput, requiredNote, row, select, textInput } from "../dom";
import { credentialSlot, isRelateLocked, slotStateFrom, slotValue, type FormContext, type KindForm, type SlotState } from "../widgets";

type Method = (typeof HTTP_METHODS)[number];

interface RuleDraft {
  readonly id: string;
  path: string;
  methods: Method[];
}
interface OriginDraft {
  name: string;
  origin: string;
  rules: RuleDraft[];
}
interface CredentialDraft {
  slot: SlotState;
  in: "header" | "query";
  name: string;
  format: string;
}

const newRule = (): RuleDraft => ({ id: crypto.randomUUID(), path: "/", methods: ["GET"] });

function toDrafts(origins: readonly EgressOrigin[] | undefined): OriginDraft[] {
  if (origins === undefined) return [{ name: "", origin: "", rules: [] }];
  return origins.map((o) => ({ name: o.name, origin: o.origin, rules: o.rules.map((r) => ({ id: r.id ?? crypto.randomUUID(), path: r.path, methods: [...r.methods] })) }));
}

function fromDrafts(drafts: readonly OriginDraft[]): EgressOrigin[] {
  return drafts.map((o) => ({ name: o.name, origin: o.origin, rules: o.rules.map((r) => ({ id: r.id, path: r.path, methods: HTTP_METHODS.filter((m) => r.methods.includes(m)) })) }));
}

/** Editable origins, each with optional prefix rules (Connection only). */
function egressEditor(drafts: OriginDraft[]): HTMLElement {
  const holder = el("div", "", "egress");
  const render = (): void => {
    holder.replaceChildren();
    drafts.forEach((o, oi) => {
      const originBox = el("div", "", "origin");
      const nameIn = dnsLabelInput(o.name, "e.g. api", (v) => {
        o.name = v;
      });
      const urlIn = httpsInput(o.origin, "api.example.com", (v) => {
        o.origin = v;
      });
      urlIn.input.classList.add("wide");
      const removeOrigin = button("Remove origin", () => {
        drafts.splice(oi, 1);
        render();
      }, "small danger");
      removeOrigin.disabled = drafts.length <= 1;
      originBox.append(
        box("div", "origin-head", el("strong", `Origin ${oi + 1}`), " ", removeOrigin),
        row("Name", nameIn.input, nameIn.rule),
        row("Origin", urlIn.field, el("span", "host name and optional :port, no path", "muted small-text type-note")),
      );

      const rules = box("div", "rules", el("h5", "Rules"));
      if (o.rules.length === 0) {
        rules.append(hint("No rules: every method on every path of this origin is allowed. Add a rule to allow only some paths and methods; everything else is then denied."));
      } else {
        rules.append(hint("Only requests matching a rule are allowed. Each rule allows its path and anything after it. Removing the last rule allows everything again."));
      }
      o.rules.forEach((r, ri) => {
        const path = textInput(r.path, "/path", (v) => {
          r.path = v;
        });
        path.classList.add("mono", "wide");
        path.setAttribute("aria-label", `Rule ${ri + 1} path prefix`);
        const methods = el("div", "", "methods");
        for (const m of HTTP_METHODS) {
          const c = checkbox(m, r.methods.includes(m), (v) => {
            r.methods = v ? [...r.methods, m] : r.methods.filter((x) => x !== m);
          });
          methods.append(c.label);
        }
        const removeRule = button("Remove rule", () => {
          o.rules.splice(ri, 1);
          render();
        }, "small danger");
        rules.append(box("div", "rule", row("Path prefix", path, " ", removeRule), row("Methods", methods)));
      });
      rules.append(
        button("Add rule", () => {
          o.rules.push(newRule());
          render();
        }, "small"),
      );
      originBox.append(rules);
      holder.append(originBox);
    });
    holder.append(
      button("Add origin", () => {
        drafts.push({ name: "", origin: "", rules: [] });
        render();
      }, "small"),
    );
  };
  render();
  return holder;
}

/** Connection (FR-090): outbound origins with optional rules, and one credential for all of them. */
export function connectionForm(obj: ObjectOf<"Connection"> | null, ctx: FormContext): KindForm {
  const drafts = toDrafts(obj?.spec.egress.origins);
  const cred = obj?.spec.credential;
  let useCredential = cred !== undefined;
  const draft: CredentialDraft = {
    slot: slotStateFrom(cred?.credentialRef, cred?.secretRef, cred?.adminRelate),
    in: cred?.in ?? "header",
    name: cred?.name ?? "Authorization",
    format: cred?.format ?? "Bearer {{value}}",
  };
  // Admin relate locks the credential and how it is sent, not the origins or rules.
  const locked = isRelateLocked(ctx, draft.slot.adminRelate);
  const credBody = el("div");
  const renderCredential = (): void => {
    credBody.replaceChildren();
    if (!useCredential) return;
    const inSel = select(
      [
        { value: "header", label: "header" },
        { value: "query", label: "query" },
      ],
      draft.in,
      (v) => {
        draft.in = v === "query" ? "query" : "header";
      },
    );
    const nameIn = textInput(draft.name, "Authorization", (v) => {
      draft.name = v;
    });
    const formatIn = textInput(draft.format, "Bearer {{value}}", (v) => {
      draft.format = v;
    });
    formatIn.classList.add("mono");
    for (const c of [inSel, nameIn, formatIn]) c.disabled = locked;
    credBody.append(
      row("Credential", credentialSlot(draft.slot, { ctx, allowedTypes: null, originalId: cred?.credentialRef?.id ?? null })),
      row("Inject in", inSel, " name ", nameIn, " format ", formatIn),
      hint("Sent on every request to every origin of this Connection. The format must end with exactly one {{value}}."),
    );
  };
  const toggle = checkbox("Inject a credential", useCredential, (v) => {
    useCredential = v;
    renderCredential();
  });
  toggle.input.disabled = locked;
  renderCredential();
  const fields = box(
    "div",
    "",
    el("h4", "Egress (outbound only)"),
    egressEditor(drafts),
    box("div", "subsection", el("h4", "Credential"), toggle.label, credBody),
  );
  return {
    fields,
    collect: () => ({
      egress: { origins: fromDrafts(drafts) },
      credential: useCredential ? { ...slotValue(draft.slot), in: draft.in, name: draft.name, format: draft.format, adminRelate: draft.slot.adminRelate ? true : undefined } : undefined,
    }),
  };
}

const SCHEME_LABELS: Readonly<Record<GitAuthScheme, string>> = {
  basic: "Basic — user name + token",
  bearer: "Bearer — Authorization: Bearer <token>",
  header: "Custom header",
};

const isScheme = (v: string): v is GitAuthScheme => GIT_AUTH_SCHEMES.some((s) => s === v);

/**
 * GitRepository (FR-110, UI-18): a Connection with exactly one remote. The person gives the remote
 * URL and, for a private repository, how to send the token; the egress (GET and POST under the
 * repository path) follows from the URL.
 */
export function gitRepositoryForm(obj: ObjectOf<"GitRepository"> | null, ctx: FormContext): KindForm {
  const auth = obj?.spec.auth;
  let url = obj?.spec.url ?? "";
  let useAuth = auth !== undefined;
  let scheme: GitAuthScheme = auth?.scheme ?? "basic";
  let username = auth?.username ?? "";
  let headerName = auth?.headerName ?? "";
  let format = auth?.format ?? "{{value}}";
  const slot = slotStateFrom(auth?.credentialRef, auth?.secretRef, auth?.adminRelate);
  const originalCredential = auth?.credentialRef?.id ?? null;
  // Admin relate locks the credential and how it is sent; the remote URL stays editable.
  const locked = isRelateLocked(ctx, slot.adminRelate);

  const egressView = el("p", "", "hint");
  const renderEgress = (): void => {
    const e = gitEgress(url);
    egressView.textContent =
      e === null
        ? "Egress: GET and POST under the repository path, once the URL is complete."
        : `Egress: GET and POST to ${e.origin} under ${e.path} (what git clone, fetch and push use). Whether pushing works depends on the token's permissions.`;
  };
  const urlField = httpsInput(url, "github.com/acme/widgets", (v) => {
    url = v;
    renderEgress();
  });
  urlField.input.classList.add("wide");
  renderEgress();

  const cloneView = el("code", "");
  const renderClone = (): void => {
    cloneView.textContent = cloneDirectory(GIT_CLONE_ROOT, ctx.getName());
  };
  renderClone();
  ctx.onNameChange(renderClone);

  // ---- credential
  const authBody = el("div");
  const renderAuth = (): void => {
    authBody.replaceChildren();
    if (!useAuth) return;
    const schemeSelect = select(
      GIT_AUTH_SCHEMES.map((s) => ({ value: s, label: SCHEME_LABELS[s] })),
      scheme,
      (v) => {
        if (!isScheme(v)) return;
        scheme = v;
        renderAuth();
      },
    );
    schemeSelect.disabled = locked;
    authBody.append(
      row("Credential", credentialSlot(slot, { ctx, allowedTypes: null, originalId: originalCredential })),
      row(
        "Scheme",
        schemeSelect,
        hint("GitHub: Basic, user name x-access-token. GitLab: Basic, user name oauth2 (or Custom header PRIVATE-TOKEN). Bitbucket Cloud: Basic, user name x-token-auth."),
      ),
    );
    if (scheme === "basic") {
      const user = textInput(username, "x-access-token", (v) => {
        username = v;
      });
      user.classList.add("mono");
      user.autocapitalize = "none";
      user.disabled = locked;
      authBody.append(row("User name", user, hint("Sent with the token as the password: Authorization: Basic base64(user name:token).")));
    } else if (scheme === "header") {
      const nameIn = textInput(headerName, "PRIVATE-TOKEN", (v) => {
        headerName = v;
      });
      nameIn.classList.add("mono");
      const formatIn = textInput(format, "{{value}}", (v) => {
        format = v;
      });
      formatIn.classList.add("mono");
      nameIn.disabled = locked;
      formatIn.disabled = locked;
      authBody.append(row("Header name", nameIn), row("Header value", formatIn, hint("Must end with exactly one {{value}}, which is replaced by the token.")));
    }
  };
  const authToggle = checkbox("Send a credential (needed for a private repository)", useAuth, (v) => {
    useAuth = v;
    renderAuth();
  });
  authToggle.input.disabled = locked;
  renderAuth();

  const fields = box(
    "div",
    "",
    row("Remote URL *", urlField.field, hint("The host and repository path, e.g. github.com/acme/widgets or bitbucket.org/team/repo. A trailing .git is optional.")),
    row("Clone directory", cloneView, hint("Set for the installation; each GitRepository is cloned into a folder named after its name above, which need not match the repository name on the remote.")),
    egressView,
    el("p", "Reminder: configure branch protection on the remote and/or scope the token to what agents need (for example read-only if agents must not push).", "reminder"),
    box("div", "subsection", el("h4", "Credential"), authToggle.label, authBody),
    requiredNote(),
  );
  return {
    fields,
    collect: () => ({
      url,
      auth: useAuth
        ? {
            ...slotValue(slot),
            scheme,
            username: scheme === "basic" && username !== "" ? username : undefined,
            headerName: scheme === "header" && headerName !== "" ? headerName : undefined,
            format: scheme === "header" ? format : undefined,
            adminRelate: slot.adminRelate ? true : undefined,
          }
        : undefined,
    }),
  };
}
