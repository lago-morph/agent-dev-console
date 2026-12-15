import type { KindModule } from '../pages/kindModule.ts'
import { ConnectionForm } from './ConnectionForm.tsx'
import { DESCRIPTION_HELP, HTTP_METHODS, newId, newOrigin, type State } from './connectionModel.ts'

export const connectionModule: KindModule<'Connection', State> = {
  kind: 'Connection',
  needs: ['Credential'],
  descriptionHelp: DESCRIPTION_HELP,
  init: (r) => {
    const cred = r?.spec.credential
    return {
      origins:
        r === null
          ? [newOrigin()]
          : r.spec.egress.origins.map((o) => ({
              key: newId(),
              name: o.name,
              origin: o.origin,
              rules: (o.rules ?? []).map((rule) => ({ key: newId(), id: rule.id, path: rule.path, methods: [...rule.methods] })),
            })),
      useCredential: cred !== undefined,
      credential: { credentialRef: cred?.credentialRef, secretRef: cred?.secretRef },
      adminRelate: cred?.adminRelate === true,
      location: cred?.in ?? 'header',
      headerName: cred?.name ?? 'Authorization',
      format: cred?.in === 'query' ? 'Bearer {{value}}' : (cred?.format ?? 'Bearer {{value}}'),
    }
  },
  toSpec: (s) => ({
    egress: {
      origins: s.origins.map((o) => ({
        name: o.name,
        origin: o.origin ?? '',
        rules: o.rules.map((r) => ({ ...(r.id !== undefined ? { id: r.id } : {}), path: r.path, methods: HTTP_METHODS.filter((m) => r.methods.includes(m)) })),
      })),
    },
    ...(s.useCredential
      ? {
          credential: {
            ...(s.credential.credentialRef !== undefined ? { credentialRef: s.credential.credentialRef } : {}),
            ...(s.credential.secretRef !== undefined ? { secretRef: s.credential.secretRef } : {}),
            in: s.location,
            name: s.headerName,
            format: s.location === 'query' ? '{{value}}' : s.format,
            ...(s.adminRelate ? { adminRelate: true } : {}),
          },
        }
      : {}),
  }),
  contains: (spec) =>
    spec.credential?.credentialRef !== undefined ? [{ kind: 'Credential', name: spec.credential.credentialRef.name }] : [],
  Form: ConnectionForm,
}
