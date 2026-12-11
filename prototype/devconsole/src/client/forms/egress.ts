import { CLONE_DIRECTORY_DEFAULT } from "../../shared/config";
import { HTTP_METHODS, type EgressOrigin, type ObjectOf } from "../../shared/model";
import { allowsPush } from "../../shared/rules";
import { box, button, checkbox, el, hint, row, select, textInput } from "../dom";
import { credentialSlot, lockNote, slotStateFrom, slotValue, type FormContext, type KindForm, type SlotState } from "../widgets";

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
  if (origins === undefined) return [{ name: "", origin: "https://", rules: [newRule()] }];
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
        binding: b === undefined ? null : { slot: slotStateFrom(b.credentialRef, b.secretRef), in: b.in, name: b.name, format: b.format, originalId: b.credentialRef?.id ?? null },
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
      credentialBinding: r.binding === null ? undefined : { ...slotValue(r.binding.slot), in: r.binding.in, name: r.binding.name, format: r.binding.format },
    })),
  }));
}

/** Editable origins → rules → optional credential binding (Connection and GitRepository). */
function egressEditor(drafts: OriginDraft[], ctx: FormContext, onChange: () => void): HTMLElement {
  const holder = el("div", "", "egress");
  const render = (): void => {
    holder.replaceChildren();
    drafts.forEach((o, oi) => {
      const originBox = el("div", "", "origin");
      const nameIn = textInput(o.name, "origin name, e.g. api", (v) => {
        o.name = v;
      });
      const urlIn = textInput(o.origin, "https://host[:port]", (v) => {
        o.origin = v;
        onChange();
      });
      urlIn.classList.add("mono", "wide");
      nameIn.disabled = ctx.locked && o.rules.some((r) => r.binding !== null);
      const removeOrigin = button("Remove origin", () => {
        drafts.splice(oi, 1);
        render();
        onChange();
      }, "small danger");
      removeOrigin.disabled = drafts.length <= 1 || (ctx.locked && o.rules.some((r) => r.binding !== null));
      originBox.append(box("div", "origin-head", el("strong", `Origin ${oi + 1}`), " ", removeOrigin), row("Name", nameIn), row("Origin", urlIn));

      o.rules.forEach((r, ri) => {
        const ruleBox = el("div", "", "rule");
        const bindingLocked = ctx.locked && r.binding !== null;
        const ruleName = textInput(r.name, "rule name, e.g. repo-read", (v) => {
          r.name = v;
        });
        ruleName.disabled = bindingLocked;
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
        const path = textInput(r.path, "/path", (v) => {
          r.path = v;
          onChange();
        });
        path.classList.add("mono", "wide");
        const methods = el("div", "", "methods");
        for (const m of HTTP_METHODS) {
          const c = checkbox(m, r.methods.includes(m), (v) => {
            r.methods = v ? [...r.methods, m] : r.methods.filter((x) => x !== m);
            onChange();
          });
          methods.append(c.label);
        }
        const removeRule = button("Remove rule", () => {
          o.rules.splice(ri, 1);
          render();
          onChange();
        }, "small danger");
        removeRule.disabled = o.rules.length <= 1 || bindingLocked;
        ruleBox.append(box("div", "origin-head", el("strong", `Rule ${ri + 1}`), " ", removeRule), row("Name", ruleName), row("Path", match, " ", path), row("Methods", methods));

        const bindToggle = checkbox("Inject a credential", r.binding !== null, (v) => {
          r.binding = v ? newBinding() : null;
          render();
        });
        bindToggle.input.disabled = ctx.locked;
        const bindingBox = box("div", "binding", bindToggle.label, " ", lockNote(ctx.locked));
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
          for (const c of [inSel, nameIn2, formatIn]) c.disabled = ctx.locked;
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
        drafts.push({ name: "", origin: "https://", rules: [newRule()] });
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
  const fields = box("div", "", el("h4", "Egress (outbound only)"), egressEditor(drafts, ctx, () => undefined));
  return { fields, collect: () => ({ egress: { origins: fromDrafts(drafts) } }) };
}

/** GitRepository (FR-110, UI-18): URL, egress, clone directory and the branch-protection reminder. */
export function gitRepositoryForm(obj: ObjectOf<"GitRepository"> | null, ctx: FormContext): KindForm {
  const drafts = toDrafts(obj?.spec.egress.origins);
  let url = obj?.spec.url ?? "";
  let directory = obj?.spec.cloneInstructions?.directory ?? "";
  const reminder = el("p", "", "reminder");
  const updateReminder = (): void => {
    const push = allowsPush({ permissions: { adminEdit: false, adminConnect: false, adminRelate: false }, url, egress: { origins: fromDrafts(drafts) } });
    reminder.textContent = push
      ? "These rules allow pushing (POST …/git-receive-pack). Configure branch protection on the remote and/or scope the token so agents cannot push to protected branches."
      : "Reminder: configure branch protection on the remote and/or scope the token to what agents need.";
    reminder.classList.toggle("emphasis", push);
  };
  const urlIn = textInput(url, "https://github.com/acme/widgets.git", (v) => {
    url = v;
  });
  urlIn.classList.add("mono", "wide");
  const dirIn = textInput(directory, CLONE_DIRECTORY_DEFAULT, (v) => {
    directory = v;
  });
  dirIn.classList.add("mono", "wide");
  const fields = box(
    "div",
    "",
    row("Remote URL", urlIn, hint("HTTPS; its origin must be one of the egress origins.")),
    row("Clone directory", dirIn),
    reminder,
    el("h4", "Egress"),
    egressEditor(drafts, ctx, updateReminder),
  );
  updateReminder();
  return {
    fields,
    collect: () => ({ url, egress: { origins: fromDrafts(drafts) }, cloneInstructions: directory === "" ? undefined : { directory } }),
  };
}
