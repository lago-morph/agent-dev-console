import { listProviders } from '../api/models.ts'
import type { KindModule } from '../pages/kindModule.ts'
import { ModelForm, type State } from './ModelForm.tsx'
import { fieldsToSpec, initialFieldText, providersOf } from './modelFields.ts'

export const modelModule: KindModule<'Model', State> = {
  kind: 'Model',
  needs: ['Credential'],
  loadExtra: listProviders,
  init: (r, _config, extra) => {
    const providers = providersOf(extra)
    const provider = r?.spec.provider ?? providers[0]?.name ?? 'anthropic'
    const defs = providers.find((p) => p.name === provider)?.fields ?? []
    return {
      provider,
      modelId: r?.spec.modelId ?? providers[0]?.models[0] ?? '',
      baseUrl: r?.spec.baseUrl,
      credential: { credentialRef: r?.spec.credentialRef, secretRef: r?.spec.secretRef },
      credentialAdminRelate: r?.spec.credentialAdminRelate === true,
      fields: initialFieldText(defs, r?.spec.fields),
      defs,
    }
  },
  toSpec: (s) => {
    const fields = fieldsToSpec(s.defs, s.fields)
    return {
      provider: s.provider,
      modelId: s.modelId,
      baseUrl: s.baseUrl ?? '',
      ...(s.credential.credentialRef !== undefined ? { credentialRef: s.credential.credentialRef } : {}),
      ...(s.credential.secretRef !== undefined ? { secretRef: s.credential.secretRef } : {}),
      ...(s.credentialAdminRelate ? { credentialAdminRelate: true } : {}),
      ...(fields !== undefined ? { fields } : {}),
    }
  },
  contains: (spec) => (spec.credentialRef !== undefined ? [{ kind: 'Credential', name: spec.credentialRef.name }] : []),
  Form: ModelForm,
}
