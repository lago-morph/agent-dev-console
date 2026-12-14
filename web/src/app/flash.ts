// A one-shot message shown on the next page (e.g. "Worker 'x' saved.").
// Read with useFlash: peeked on mount, cleared after (StrictMode-safe).
import { useEffect, useState } from 'react'

let pending: string | null = null

export function setFlash(message: string): void {
  pending = message
}

export function useFlash(): string | null {
  const [flash] = useState(() => pending)
  useEffect(() => {
    pending = null
  }, [])
  return flash
}
