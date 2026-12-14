// Model-specific field values (00 §19.4, 05 §3.2.1): typed as text in the
// form, converted to the field type on save; empty fields are not sent.
import type { Schemas } from '../api/client.ts'

type Def = Schemas['ModelFieldDef']

export const defaultText = (d: Def): string =>
  d.default === undefined || d.default === null
    ? ''
    : typeof d.default === 'object'
      ? JSON.stringify(d.default)
      : String(d.default)

/** Form text of each field: the stored value, or the default of a required field. */
export function initialFieldText(defs: readonly Def[], stored: Record<string, unknown> | undefined): Record<string, string> {
  const out: Record<string, string> = {}
  for (const d of defs) {
    const v = stored?.[d.name]
    if (v !== undefined && v !== null) out[d.name] = typeof v === 'object' ? JSON.stringify(v) : String(v)
    else if (d.required === true) out[d.name] = defaultText(d)
  }
  return out
}

function convert(d: Def, raw: string): unknown {
  switch (d.type) {
    case 'boolean':
      return raw === 'true'
    case 'integer': {
      const n = Number(raw)
      return Number.isInteger(n) ? n : raw
    }
    case 'json':
      try {
        return JSON.parse(raw) as unknown
      } catch {
        return raw
      }
    default:
      return raw
  }
}

/**
 * The `fields` of the spec: non-empty values only; a required field left
 * empty gets its default (it cannot be emptied). Undefined when nothing is set.
 */
export function fieldsToSpec(defs: readonly Def[], text: Record<string, string>): Record<string, unknown> | undefined {
  const out: Record<string, unknown> = {}
  for (const d of defs) {
    let raw = (text[d.name] ?? '').trim()
    if (raw === '' && d.required === true) raw = defaultText(d)
    if (raw !== '') out[d.name] = convert(d, raw)
  }
  return Object.keys(out).length === 0 ? undefined : out
}

export const MODEL_CREDENTIAL_TYPES: readonly Schemas['CredentialType'][] = ['api-key', 'bearer-token']

export function providersOf(extra: unknown): Schemas['Provider'][] {
  return (extra as Schemas['Provider'][] | undefined) ?? []
}
