// "Act as user" (UI-55, FR-241, 00 §28): an admin's switch to user
// permissions, remembered per browser in localStorage. While it is on, every
// API call carries X-ADC-Act-As: user and the server decides as for a user;
// the server ignores the header for a user. If storage is unavailable the
// choice lasts for the page only.

export const ACT_AS_KEY = 'adc-act-as-user'
export const ACT_AS_HEADER = 'X-ADC-Act-As'

let fallback = false

export function actingAsUser(): boolean {
  try {
    return window.localStorage.getItem(ACT_AS_KEY) === 'true'
  } catch {
    return fallback
  }
}

export function setActingAsUser(on: boolean): void {
  fallback = on
  try {
    if (on) window.localStorage.setItem(ACT_AS_KEY, 'true')
    else window.localStorage.removeItem(ACT_AS_KEY)
  } catch {
    // Storage unavailable: the choice lasts for this page only.
  }
}
