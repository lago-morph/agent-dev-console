import type { Kind } from '../api/kinds.ts'

export const DELETE_BLOCKED_TOOLTIP = "Remove this object's relationships before deleting it."

/** The text of the delete confirmation (UI-15; neutral wording, SP-17). */
export function deleteConfirmText(kind: Kind, name: string): string {
  const head = `Delete ${kind} '${name}'? Only this object is removed.`
  return kind === 'Credential' ? `${head} Its value is deleted as well.` : head
}
