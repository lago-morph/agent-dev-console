// Pure helpers of the shared form controls.

/** The FR-030 rule shown next to every DNS-label field (UI-51). */
export const DNS_LABEL_RULE = "lowercase letters, digits and '-'; starts and ends with a letter or digit; at most 63"

/** Keeps only `allowed` characters (lowercased first when `lowercase`). */
export function restrict(raw: string, allowed: RegExp, lowercase: boolean): string {
  return [...(lowercase ? raw.toLowerCase() : raw)].filter((ch) => allowed.test(ch)).join('')
}

/** Text after the fixed `https://` label for a stored URL. */
export function urlRest(url: string | undefined): string {
  return (url ?? '').replace(/^https:\/\//i, '')
}
