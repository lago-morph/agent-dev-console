import { PROMPT_MAX_BYTES, type ObjectOf } from "../../shared/model";
import { box, el, row, textArea } from "../dom";
import type { FormContext, KindForm } from "../widgets";

const bytes = (s: string): number => new TextEncoder().encode(s).length;

/** Prompt: text (at most 64 KiB). */
export function promptForm(obj: ObjectOf<"Prompt"> | null, _ctx: FormContext): KindForm {
  let text = obj?.spec.text ?? "";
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
  const fields = box("div", "", row("Text", area, counter));
  if (obj !== null) fields.append(el("p", "Editing this Prompt changes every Worker that references it.", "hint"));
  return {
    fields,
    collect: () => ({ text }),
  };
}
