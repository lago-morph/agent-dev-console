import type { KindModule } from '../pages/kindModule.ts'
import { EndpointDetail } from './EndpointDetail.tsx'
import { EndpointForm } from './EndpointForm.tsx'
import { defaultSides, type State } from './endpointModel.ts'

export const endpointModule: KindModule<'Endpoint', State> = {
  kind: 'Endpoint',
  needs: ['Credential'],
  init: (r, config) => {
    const s = r?.spec
    const sides = s === undefined ? defaultSides(config) : { internal: s.internal === true, external: s.external === true }
    return {
      type: s?.type ?? 'open',
      credential: { credentialRef: s?.credentialRef, secretRef: s?.secretRef },
      adminRelate: s?.credentialAdminRelate === true,
      ...sides,
      externalConfigUrl: s?.webhook?.externalConfigUrl,
      includeHeaders: (s?.webhook?.payload?.includeHeaders ?? []).join(', '),
      preamble: s?.webhook?.payload?.preamble ?? '',
    }
  },
  toSpec: (s) => {
    const headers = s.includeHeaders
      .split(',')
      .map((h) => h.trim())
      .filter((h) => h !== '')
    const payload = {
      ...(headers.length > 0 ? { includeHeaders: headers } : {}),
      ...(s.preamble !== '' ? { preamble: s.preamble } : {}),
    }
    const webhook = {
      ...(s.externalConfigUrl !== undefined ? { externalConfigUrl: s.externalConfigUrl } : {}),
      ...(Object.keys(payload).length > 0 ? { payload } : {}),
    }
    return {
      type: s.type,
      ...(s.type !== 'open' && s.credential.credentialRef !== undefined ? { credentialRef: s.credential.credentialRef } : {}),
      ...(s.type !== 'open' && s.credential.secretRef !== undefined ? { secretRef: s.credential.secretRef } : {}),
      ...(s.type !== 'open' && s.adminRelate ? { credentialAdminRelate: true } : {}),
      internal: s.internal,
      external: s.external,
      ...(s.type === 'webhook' && Object.keys(webhook).length > 0 ? { webhook } : {}),
    }
  },
  contains: (spec) => (spec.credentialRef !== undefined ? [{ kind: 'Credential', name: spec.credentialRef.name }] : []),
  Form: EndpointForm,
  Derived: EndpointDetail,
}
