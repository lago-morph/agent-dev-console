import { setCredentialValue } from '../api/credentials.ts'
import type { KindModule } from '../pages/kindModule.ts'
import { CredentialForm, type State } from './CredentialForm.tsx'

export const credentialModule: KindModule<'Credential', State> = {
  kind: 'Credential',
  init: (r) => ({ type: r?.spec.type ?? 'api-key', value: '', changed: false }),
  toSpec: (s) => ({ type: s.type }),
  contains: () => [],
  createExtras: (s) => ({ value: { data: s.value } }),
  saveExtra: async (s, name, baseCommit) => {
    if (!s.changed) return null
    return (await setCredentialValue(name, s.value, baseCommit)) ?? baseCommit
  },
  Form: CredentialForm,
}
