/**
 * A random webhook-compatible secret: `whsec_` + base64 of 32 random bytes
 * from crypto.getRandomValues, made in the browser only (UI-12, 00 §19.6
 * Q-50, D-Q-43). Also serves as a GitHub webhook secret (00 §19.7 Q-58).
 */
export function generateSecret(): string {
  const bytes = crypto.getRandomValues(new Uint8Array(32))
  let binary = ''
  for (const b of bytes) binary += String.fromCharCode(b)
  return `whsec_${btoa(binary)}`
}
