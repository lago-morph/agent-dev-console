import type { Schemas } from '../api/client.ts'

export type Scheme = Schemas['GitAuth']['scheme']

export const SCHEMES: readonly { value: Scheme; label: string }[] = [
  { value: 'bearer', label: 'Bearer — Authorization: Bearer <token>' },
  { value: 'basic', label: 'Basic — user name + token' },
  { value: 'header', label: 'Custom header' },
]

