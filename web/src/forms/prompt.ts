import type { KindModule } from '../pages/kindModule.ts'
import { PromptForm, type State } from './PromptForm.tsx'

export const promptModule: KindModule<'Prompt', State> = {
  kind: 'Prompt',
  init: (r) => ({ text: r?.spec.text ?? '' }),
  toSpec: (s) => ({ text: s.text }),
  contains: () => [],
  Form: PromptForm,
}
