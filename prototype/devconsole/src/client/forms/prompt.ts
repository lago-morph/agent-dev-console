import { PROMPT_MAX_BYTES, type ObjectOf } from "../../shared/model";
import { box, el, row, select, textArea } from "../dom";
import type { FormContext, KindForm } from "../widgets";

const bytes = (s: string): number => new TextEncoder().encode(s).length;

/** Prompt: text (at most 64 KiB) and format. */
export function promptForm(obj: ObjectOf<"Prompt"> | null, _ctx: FormContext): KindForm {
  let text = obj?.spec.text ?? "";
  let format = obj?.spec.format ?? "markdown";
  const counter = el("p", "", "hint");
  const update = (): void => {
    const n = bytes(text);
    counter.textContent = `${n} / ${PROMPT_MAX_BYTES} bytes`;
    counter.classList.toggle("over", n > PROMPT_MAX_BYTES);
  };
  const area = textArea(text, 14, (v) => {
    text = v;
    update();
  });
  area.classList.add("mono");
  update();
  const formatSelect = select(
    [
      { value: "markdown", label: "markdown" },
      { value: "plain", label: "plain" },
    ],
    format,
    (v) => {
      format = v === "plain" ? "plain" : "markdown";
    },
  );
  const fields = box("div", "", row("Text", area, counter), row("Format", formatSelect));
  if (obj !== null) fields.append(el("p", "Editing this Prompt changes every Worker that references it.", "hint"));
  return {
    fields,
    collect: () => ({ text, format }),
  };
}
