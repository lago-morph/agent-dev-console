import type { KindModule } from '../pages/kindModule.ts'
import { GitRepositoryForm, type State } from './GitRepositoryForm.tsx'

export const gitRepositoryModule: KindModule<'GitRepository', State> = {
  kind: 'GitRepository',
  needs: ['Credential'],
  init: (r) => {
    const auth = r?.spec.auth
    return {
      url: r?.spec.url,
      useAuth: auth !== undefined,
      credential: { credentialRef: auth?.credentialRef, secretRef: auth?.secretRef },
      adminRelate: auth?.adminRelate === true,
      scheme: auth?.scheme ?? 'basic',
      username: auth?.username ?? '',
      headerName: auth?.headerName ?? '',
      format: auth?.format ?? '{{value}}',
    }
  },
  toSpec: (s) => ({
    url: s.url ?? '',
    ...(s.useAuth
      ? {
          auth: {
            ...(s.credential.credentialRef !== undefined ? { credentialRef: s.credential.credentialRef } : {}),
            ...(s.credential.secretRef !== undefined ? { secretRef: s.credential.secretRef } : {}),
            scheme: s.scheme,
            ...(s.scheme === 'basic' ? { username: s.username } : {}),
            ...(s.scheme === 'header' ? { headerName: s.headerName, format: s.format } : {}),
            ...(s.adminRelate ? { adminRelate: true } : {}),
          },
        }
      : {}),
  }),
  contains: (spec) => (spec.auth?.credentialRef !== undefined ? [{ kind: 'Credential', name: spec.auth.credentialRef.name }] : []),
  Form: GitRepositoryForm,
}
