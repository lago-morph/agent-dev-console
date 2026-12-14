// Prompt form (05 §3.5; no format field, spec-changes item 16). Ported from
// prototype/devconsole/src/client/forms/prompt.ts.
import { useId } from 'react'
import { Row } from '../components/inputs.tsx'
import type { KindFormProps } from '../pages/kindModule.ts'

export interface State {
  readonly text: string
}

const bytes = (s: string): number => new TextEncoder().encode(s).length

export function PromptForm({ state, setState, ctx }: KindFormProps<'Prompt', State>) {
  const id = useId()
  const limit = ctx.session.config.limits.promptBytes
  const n = bytes(state.text)
  return (
    <>
      <Row label="Text" required htmlFor={id}>
        <textarea
          id={id}
          className="mono"
          rows={14}
          required
          value={state.text}
          onChange={(e) => setState({ text: e.target.value })}
        />
        <p className={n > limit ? 'hint over' : 'hint'}>
          {n} / {limit} bytes
        </p>
      </Row>
      {!ctx.creating && <p className="hint">Editing this Prompt changes every Worker that references it.</p>}
    </>
  )
}
