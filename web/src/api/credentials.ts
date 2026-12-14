// Credential value calls (E13, E16). The value is never kept outside the
// form's component state (NFR-001).
import { api, call } from './client.ts'

/** Sets the value (E13); returns the commit that bumped `valueVersion`. */
export async function setCredentialValue(name: string, data: string, baseCommit: string): Promise<string | null> {
  const r = await call(
    api.PUT('/api/v1/credentials/{name}/value', {
      params: { path: { name }, header: { 'X-ADC-Base-Commit': baseCommit } },
      body: { data },
    }),
  )
  return r.commit
}

/** Displays the stored value (E16). */
export async function displayCredentialValue(name: string): Promise<string> {
  const r = await call(api.POST('/api/v1/credentials/{name}/value:display', { params: { path: { name } } }))
  return r.data.value
}
