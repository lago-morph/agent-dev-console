// Human-readable error messages (UI-14, UI-40, 04 §3.1 failure modes).
import { ApiError, NetworkError, type Schemas } from '../api/client.ts'

type ObjRef = Schemas['ObjRef']

export const refText = (r: ObjRef): string => `${r.kind} '${r.name}'`

/** One 403 violation naming the flag and the resource (UI-14, FR-023). */
export function violationText(v: Schemas['Violation']): string {
  const res = refText(v.resource)
  switch (v.reason) {
    case 'adminEdit':
      return `${res} has Admin edit set: only an admin can change or delete it.`
    case 'adminConnect':
      return `${res} has Admin connect set: only an admin can add it to another object.`
    case 'adminRelate': {
      const a = v.association
      const what = a?.target !== undefined ? `${refText(a.target)} (${a.role})` : a !== undefined ? a.role : 'a relationship'
      return `The relationship of ${res} to ${what} has Admin relate set: only an admin can change or remove it.`
    }
    case 'adminOnlyKind':
      return `Only an admin can create a ${v.resource.kind}.`
    case 'flagsAdminOnly':
      return `Only an admin can change the permission flags of ${res}.`
    case 'credentialValue':
      return `You may not set or display the value of ${res}.`
    case 'secretRefAdminOnly': {
      const slot = v.association !== undefined ? ` (${v.association.role})` : ''
      return `Only an admin can set, change or remove a Kubernetes Secret as the credential of ${res}${slot}.`
    }
  }
}

/** One-line text of an error thrown by an API call. */
export function errorText(error: unknown): string {
  if (error instanceof ApiError) {
    const p = error.problem
    return p.detail !== undefined && p.detail !== '' ? `${p.title}: ${p.detail}` : p.title
  }
  if (error instanceof NetworkError) return error.message
  return error instanceof Error ? error.message : String(error)
}
