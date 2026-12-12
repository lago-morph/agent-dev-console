import { ApiError } from "@lago-morph/prototype-framework/client";
import type { ForbiddenBody, InUseBody, InvalidBody } from "../shared/types";

/** Creates an element with text content (never HTML). */
export function el<K extends keyof HTMLElementTagNameMap>(tag: K, text = "", className = ""): HTMLElementTagNameMap[K] {
  const node = document.createElement(tag);
  node.textContent = text;
  if (className !== "") node.className = className;
  return node;
}

/** An element holding the given children. */
export function box<K extends keyof HTMLElementTagNameMap>(tag: K, className: string, ...children: (Node | string)[]): HTMLElementTagNameMap[K] {
  const node = el(tag, "", className);
  node.append(...children);
  return node;
}

export function button(text: string, onClick: () => void, className = ""): HTMLButtonElement {
  const b = el("button", text, className);
  b.type = "button";
  b.addEventListener("click", onClick);
  return b;
}

export function link(text: string, hash: string, className = ""): HTMLAnchorElement {
  const a = el("a", text, className);
  a.href = hash;
  return a;
}

export function textInput(value: string, placeholder = "", onInput?: (v: string) => void): HTMLInputElement {
  const input = el("input");
  input.type = "text";
  input.value = value;
  input.placeholder = placeholder;
  if (onInput !== undefined) input.addEventListener("input", () => onInput(input.value));
  return input;
}

/** Turns off phone/tablet auto-capitalisation, autocorrect and spell-check on an input. */
function plainTyping(input: HTMLInputElement): void {
  input.autocapitalize = "none";
  input.setAttribute("autocorrect", "off");
  input.autocomplete = "off";
  input.spellcheck = false;
}

/**
 * A text input that only accepts the given characters: typed uppercase becomes lowercase when
 * `lowercase` is set, and any other character is dropped as it is typed or pasted.
 */
export function restrictedInput(value: string, placeholder: string, allowed: RegExp, lowercase: boolean, onInput?: (v: string) => void): HTMLInputElement {
  const input = textInput(value, placeholder);
  plainTyping(input);
  input.addEventListener("input", () => {
    const raw = input.value;
    const clean = [...(lowercase ? raw.toLowerCase() : raw)].filter((ch) => allowed.test(ch)).join("");
    if (clean !== raw) {
      const caret = input.selectionStart ?? clean.length;
      const removedBefore = raw.length - clean.length;
      input.value = clean;
      const at = Math.max(0, Math.min(clean.length, caret - removedBefore));
      input.setSelectionRange(at, at);
    }
    onInput?.(input.value);
  });
  return input;
}

export const DNS_LABEL_RULE = "lowercase letters, digits and '-'; starts and ends with a letter or digit; at most 63";

/** An input for a DNS-label name (lowercase letters, digits, '-'), with the rule shown beside it. */
export function dnsLabelInput(value: string, placeholder: string, onInput?: (v: string) => void): { input: HTMLInputElement; rule: HTMLElement } {
  const input = restrictedInput(value, placeholder, /[a-z0-9-]/, true, onInput);
  input.maxLength = 63;
  input.classList.add("mono");
  return { input, rule: el("span", DNS_LABEL_RULE, "muted small-text type-note") };
}

/**
 * A URL input behind a fixed "https://" label: the field takes the rest of the URL. The value
 * passed in and out is the whole URL ("" when the field is empty). A pasted "https://" is dropped.
 */
export function httpsInput(value: string, placeholder: string, onInput?: (url: string) => void): { field: HTMLSpanElement; input: HTMLInputElement } {
  const input = textInput(value.replace(/^https:\/\//, ""), placeholder);
  plainTyping(input);
  input.classList.add("mono");
  input.addEventListener("input", () => {
    const rest = input.value.trim().replace(/^https:\/\//i, "");
    if (rest !== input.value.trim()) input.value = rest;
    onInput?.(rest === "" ? "" : `https://${rest}`);
  });
  const field = box("span", "url-field", el("span", "https://", "url-prefix mono"), input);
  return { field, input };
}

export function textArea(value: string, rows: number, onInput?: (v: string) => void): HTMLTextAreaElement {
  const area = el("textarea");
  area.value = value;
  area.rows = rows;
  if (onInput !== undefined) area.addEventListener("input", () => onInput(area.value));
  return area;
}

export interface Option {
  readonly value: string;
  readonly label: string;
  readonly disabled?: boolean;
}

export function select(options: readonly Option[], value: string, onChange?: (v: string) => void): HTMLSelectElement {
  const s = el("select");
  for (const o of options) {
    const opt = el("option", o.label);
    opt.value = o.value;
    opt.disabled = o.disabled === true;
    s.append(opt);
  }
  s.value = value;
  if (onChange !== undefined) s.addEventListener("change", () => onChange(s.value));
  return s;
}

export function checkbox(label: string, checked: boolean, onChange?: (v: boolean) => void): { label: HTMLLabelElement; input: HTMLInputElement } {
  const input = el("input");
  input.type = "checkbox";
  input.checked = checked;
  if (onChange !== undefined) input.addEventListener("change", () => onChange(input.checked));
  const wrap = box("label", "check", input, ` ${label}`);
  return { label: wrap, input };
}

let fieldCounter = 0;

/** A labelled form row; the label names the first control when that is a field (for screen readers and tests). */
export function row(label: string, ...controls: (Node | string)[]): HTMLDivElement {
  const caption = el("label", label, "row-label");
  const lead = controls[0];
  const first = lead instanceof HTMLElement && lead.classList.contains("url-field") ? (lead.querySelector("input") ?? lead) : lead;
  if (first instanceof HTMLInputElement || first instanceof HTMLSelectElement || first instanceof HTMLTextAreaElement) {
    if (first.id === "") first.id = `field-${++fieldCounter}`;
    caption.htmlFor = first.id;
  }
  return box("div", "row", caption, box("div", "row-controls", ...controls));
}

export function badge(text: string, className = ""): HTMLSpanElement {
  return el("span", text, `badge ${className}`.trim());
}

export function hint(text: string, className = ""): HTMLParagraphElement {
  return el("p", text, `hint ${className}`.trim());
}

/** The footnote for labels marked with "*". */
export function requiredNote(): HTMLParagraphElement {
  return hint("* required", "required-note");
}

export function card(title: string, ...children: (Node | string)[]): HTMLElement {
  return box("section", "card", el("h3", title), ...children);
}

/** A monospace value with a Copy button. */
export function copyable(value: string): HTMLSpanElement {
  const status = el("span", "", "copy-status");
  const copy = button("Copy", () => {
    navigator.clipboard.writeText(value).then(
      () => {
        status.textContent = "copied";
      },
      () => {
        status.textContent = "copy failed";
      },
    );
  }, "small");
  return box("span", "copyable", el("code", value), " ", copy, status);
}

function isRecord(v: unknown): v is Record<string, unknown> {
  return typeof v === "object" && v !== null && !Array.isArray(v);
}

function isInvalid(b: unknown): b is InvalidBody {
  return isRecord(b) && b["code"] === "invalid" && Array.isArray(b["errors"]);
}

function isForbidden(b: unknown): b is ForbiddenBody {
  return isRecord(b) && b["code"] === "forbidden" && Array.isArray(b["denials"]);
}

function isInUse(b: unknown): b is InUseBody {
  return isRecord(b) && b["code"] === "inUse" && Array.isArray(b["referrers"]) && Array.isArray(b["contains"]);
}

function list(items: readonly string[]): HTMLUListElement {
  const ul = el("ul");
  for (const item of items) ul.append(el("li", item));
  return ul;
}

/** A readable message for a failed call, including the request ID to look up in the log. */
export function describeError(error: unknown): string {
  if (error instanceof ApiError) {
    return error.requestId === null ? `${error.code}: ${error.message}` : `${error.code}: ${error.message} (request ${error.requestId})`;
  }
  return error instanceof Error ? error.message : String(error);
}

/** An error box: validation errors, denials or referrers from the API, always with the request ID. */
export function errorView(error: unknown): HTMLElement {
  const view = el("div", "", "error");
  view.setAttribute("role", "alert");
  if (!(error instanceof ApiError)) {
    view.append(el("strong", describeError(error)));
    return view;
  }
  const b = error.body;
  if (isInvalid(b)) {
    view.append(el("strong", "The object is not valid:"), list(b.errors.map(String)));
  } else if (isForbidden(b)) {
    view.append(el("strong", "Forbidden:"), list(b.denials.map((d) => `${d.message} [${d.reason}]`)));
  } else if (isInUse(b)) {
    view.append(el("strong", "Cannot delete: remove its relationships first."));
    if (b.contains.length > 0) view.append(el("p", "It holds:"), list(b.contains.map(String)));
    if (b.referrers.length > 0) view.append(el("p", "It is used by:"), list(b.referrers.map(String)));
  } else {
    view.append(el("strong", `${error.status === null ? "" : `${error.status} `}${error.code}: ${error.message}`));
  }
  if (error.requestId !== null) view.append(el("p", `Request ID: ${error.requestId}`, "mono small-text"));
  return view;
}
