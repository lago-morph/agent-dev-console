import { GIT_CLONE_ROOT } from "../../shared/config";
import { GIT_AUTH_SCHEMES, HTTP_METHODS, type EgressOrigin, type GitAuthScheme, type ObjectOf } from "../../shared/model";
import { cloneDirectory, gitEgress } from "../../shared/rules";
import { box, button, checkbox, dnsLabelInput, el, hint, httpsInput, row, select, textInput } from "../dom";
import { credentialSlot, isRelateLocked, slotStateFrom, slotValue, type FormContext, type KindForm, type SlotState } from "../widgets";

type Method = (typeof HTTP_METHODS)[number];

interface BindingDraft {
  slot: SlotState;
  in: "header" | "query";
  name: string;
  format: string;
  readonly originalId: string | null;
}
interface RuleDraft {
  name: string;
  pathMatch: "Prefix" | "Exact";
  path: string;
  methods: Method[];
  binding: BindingDraft | null;
}
interface OriginDraft {
  name: string;
  origin: string;
  rules: RuleDraft[];
}

const newRule = (): RuleDraft => ({ name: "", pathMatch: "Prefix", path: "/", methods: ["GET"], binding: null });
const newBinding = (): BindingDraft => ({ slot: slotStateFrom(undefined, undefined), in: "header", name: "Authorization", format: "Bearer {{value}}", originalId: null });

function toDrafts(origins: readonly EgressOrigin[] | undefined): OriginDraft[] {
  if (origins === undefined) return [{ name: "", origin: "", rules: [newRule()] }];
  return origins.map((o) => ({
    name: o.name,
    origin: o.origin,
    rules: o.rules.map((r) => {
      const b = r.credentialBinding;
      return {
        name: r.name,
        pathMatch: r.pathMatch,
        path: r.path,
        methods: [...r.methods],
        binding: b === undefined ? null : { slot: slotStateFrom(b.credentialRef, b.secretRef, b.adminRelate), in: b.in, name: b.name, format: b.format, originalId: b.credentialRef?.id ?? null },
      };
    }),
  }));
}

function fromDrafts(drafts: readonly OriginDraft[]): EgressOrigin[] {
  return drafts.map((o) => ({
    name: o.name,
    origin: o.origin,
    rules: o.rules.map((r) => ({
      name: r.name,
      pathMatch: r.pathMatch,
      path: r.path,
      methods: HTTP_METHODS.filter((m) => r.methods.includes(m)),
      credentialBinding:
        r.binding === null
          ? undefined
          : { ...slotValue(r.binding.slot), in: r.binding.in, name: r.binding.name, format: r.binding.format, adminRelate: r.binding.slot.adminRelate ? true : undefined },
    })),
  }));
}

/** Editable origins → rules → optional credential binding (Connection only). */
function egressEditor(drafts: OriginDraft[], ctx: FormContext): HTMLElement {
  const holder = el("div", "", "egress");
  const bindingLocked = (r: RuleDraft): boolean => r.binding !== null && isRelateLocked(ctx, r.binding.slot.adminRelate);
  const render = (): void => {
    holder.replaceChildren();
    drafts.forEach((o, oi) => {
      const originBox = el("div", "", "origin");
      // A user may not change an origin that holds a binding locked by Admin relate.
      const originLocked = o.rules.some(bindingLocked);
      const nameIn = dnsLabelInput(o.name, "e.g. api", (v) => {
        o.name = v;
      });
      const urlIn = httpsInput(o.origin, "api.example.com", (v) => {
        o.origin = v;
      });
      urlIn.input.classList.add("wide");
      nameIn.input.disabled = originLocked;
      urlIn.input.disabled = originLocked;
      const removeOrigin = button("Remove origin", () => {
        drafts.splice(oi, 1);
        render();
      }, "small danger");
      removeOrigin.disabled = drafts.length <= 1 || originLocked;
      originBox.append(
        box("div", "origin-head", el("strong", `Origin ${oi + 1}`), " ", removeOrigin),
        row("Name", nameIn.input, nameIn.rule),
        row("Origin", urlIn.field, el("span", "host name and optional :port, no path", "muted small-text type-note")),
      );

      o.rules.forEach((r, ri) => {
        const ruleBox = el("div", "", "rule");
        const locked = bindingLocked(r);
        const ruleName = dnsLabelInput(r.name, "e.g. repo-read", (v) => {
          r.name = v;
        });
        ruleName.input.disabled = locked;
        const match = select(
          [
            { value: "Prefix", label: "Prefix" },
            { value: "Exact", label: "Exact" },
          ],
          r.pathMatch,
          (v) => {
            r.pathMatch = v === "Exact" ? "Exact" : "Prefix";
          },
        );
        match.disabled = locked;
        const path = textInput(r.path, "/path", (v) => {
          r.path = v;
        });
        path.classList.add("mono", "wide");
        path.disabled = locked;
        const methods = el("div", "", "methods");
        for (const m of HTTP_METHODS) {
          const c = checkbox(m, r.methods.includes(m), (v) => {
            r.methods = v ? [...r.methods, m] : r.methods.filter((x) => x !== m);
          });
          c.input.disabled = locked;
          methods.append(c.label);
        }
        const removeRule = button("Remove rule", () => {
          o.rules.splice(ri, 1);
          render();
        }, "small danger");
        removeRule.disabled = o.rules.length <= 1 || locked;
        ruleBox.append(
          box("div", "origin-head", el("strong", `Rule ${ri + 1}`), " ", removeRule),
          row("Name", ruleName.input, ruleName.rule),
          row("Path", match, " ", path),
          row("Methods", methods),
        );

        const bindToggle = checkbox("Inject a credential", r.binding !== null, (v) => {
          r.binding = v ? newBinding() : null;
          render();
        });
        bindToggle.input.disabled = locked;
        const bindingBox = box("div", "binding", bindToggle.label);
        const b = r.binding;
        if (b !== null) {
          const inSel = select(
            [
              { value: "header", label: "header" },
              { value: "query", label: "query" },
            ],
            b.in,
            (v) => {
              b.in = v === "query" ? "query" : "header";
            },
          );
          const nameIn2 = textInput(b.name, "Authorization", (v) => {
            b.name = v;
          });
          const formatIn = textInput(b.format, "Bearer {{value}}", (v) => {
            b.format = v;
          });
          formatIn.classList.add("mono");
          for (const c of [inSel, nameIn2, formatIn]) c.disabled = locked;
          bindingBox.append(
            row("Credential", credentialSlot(b.slot, { ctx, allowedTypes: null, originalId: b.originalId })),
            row("Inject in", inSel, " name ", nameIn2, " format ", formatIn),
            hint("The format must end with exactly one {{value}}."),
          );
        }
        ruleBox.append(bindingBox);
        originBox.append(ruleBox);
      });
      originBox.append(
        button("Add rule", () => {
          o.rules.push(newRule());
          render();
        }, "small"),
      );
      holder.append(originBox);
    });
    holder.append(
      button("Add origin", () => {
        drafts.push({ name: "", origin: "", rules: [newRule()] });
        render();
      }, "small"),
    );
  };
  render();
  return holder;
}

/** Connection (FR-090): outbound egress origins and rules. */
export function connectionForm(obj: ObjectOf<"Connection"> | null, ctx: FormContext): KindForm {
  const drafts = toDrafts(obj?.spec.egress.origins);
  const fields = box("div", "", el("h4", "Egress (outbound only)"), egressEditor(drafts, ctx));
  return { fields, collect: () => ({ egress: { origins: fromDrafts(drafts) } }) };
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
  // A user may not change the remote or the credential when the credential relationship is locked.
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
  urlField.input.disabled = locked;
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
