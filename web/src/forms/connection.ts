import type { KindModule } from '../pages/kindModule.ts'
import { ConnectionForm } from './ConnectionForm.tsx'
import { credentialBinding, credentialDraft, DESCRIPTION_HELP, HTTP_METHODS, newId, newOrigin, type State } from './connectionModel.ts'

export const connectionModule: KindModule<'Connection', State> = {
  kind: 'Connection',
  needs: ['Credential'],
  descriptionHelp: DESCRIPTION_HELP,
  init: (r) => {
    // A Connection still stored with the deprecated Connection-level
    // credential shows it on every origin (the migration of docs/00 §31);
    // saving writes it per origin and drops spec.credential.
    const legacy = r?.spec.credential
    return {
      origins:
        r === null
          ? [newOrigin()]
          : r.spec.egress.origins.map((o) => ({
              key: newId(),
              storedName: o.name,
              name: o.name,
              origin: o.origin,
              rules: (o.rules ?? []).map((rule) => ({ key: newId(), id: rule.id, path: rule.path, methods: [...rule.methods] })),
              credential: credentialDraft(o.credential ?? legacy),
            })),
    }
  },
  toSpec: (s) => ({
    egress: {
      origins: s.origins.map((o) => {
        const credential = credentialBinding(o.credential)
        return {
          name: o.name,
          origin: o.origin ?? '',
          rules: o.rules.map((r) => ({ ...(r.id !== undefined ? { id: r.id } : {}), path: r.path, methods: HTTP_METHODS.filter((m) => r.methods.includes(m)) })),
          ...(credential !== undefined ? { credential } : {}),
        }
      }),
    },
  }),
  contains: (spec) => {
    const names = [
      ...spec.egress.origins.map((o) => o.credential?.credentialRef?.name),
      spec.credential?.credentialRef?.name,
    ].filter((n): n is string => n !== undefined)
    return [...new Set(names)].map((name) => ({ kind: 'Credential' as const, name }))
  },
  Form: ConnectionForm,
}
