// A minimal kind module for frame tests: a Prompt with its text. The real
// Prompt form is its own bead; this one only exercises the frame.
import type { Schemas } from '../api/client.ts'
import type { KindModule } from '../pages/kindModule.ts'

export interface TestState {
  text: string
  /** Pretend relationships the spec holds (UI-40). */
  holds: Schemas['ObjRef'][]
}

export const testPromptModule: KindModule<'Prompt', TestState> = {
  kind: 'Prompt',
  init: (r) => ({ text: r?.spec.text ?? '', holds: [] }),
  toSpec: (s) => ({ text: s.text }),
  contains: (spec) => (spec.text.includes('[holds]') ? [{ kind: 'Credential', name: 'held' }] : []),
  Form: ({ state, setState }) => (
    <label>
      Text
      <textarea value={state.text} onChange={(e) => setState({ ...state, text: e.target.value })} />
    </label>
  ),
}
