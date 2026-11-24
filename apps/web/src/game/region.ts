// Where a game's questions are from.
//
// A region is how the server writes it: "" for Global (questions written for everyone), or
// an upper-case country code such as "KE". Nothing here talks to the server or the page, so
// the rules below can be tested on their own.

/** A region the game offers. */
export interface Offered {
  code: string
  questions: number
}

let names: Intl.DisplayNames | null | undefined

/** What a player calls a region: "Kenya" for "KE", and "Global" for none. */
export function regionName(code: string | null | undefined): string {
  if (!code) return 'Global'
  if (names === undefined) {
    try {
      names = new Intl.DisplayNames(['en'], { type: 'region' })
    } catch {
      names = null // a browser without region names: the code is still readable
    }
  }
  try {
    return names?.of(code) ?? code
  } catch {
    return code // not a code the browser knows
  }
}

/**
 * The country in a language tag such as "en-KE" or "zh-Hant-TW", as a code, or "" when the
 * tag names none ("en"), or names it in a way that is not a country ("es-419").
 */
export function regionOfLanguage(tag: string | null | undefined): string {
  const m = /^[A-Za-z]{2,3}(?:[-_][A-Za-z]{4})?[-_]([A-Za-z]{2})(?:[-_]|$)/.exec(tag ?? '')
  return m ? m[1].toUpperCase() : ''
}

/** What a phone remembers about the player's choice: a code, "global", or nothing yet. */
export type Remembered = string | null

/** How a choice is written down on the phone: Global is "global", never blank, so that
 *  "chose Global" can be told from "never chose". */
export function remember(code: string): string {
  return code || 'global'
}

/**
 * The region a phone is on, as the server writes it ("" for Global).
 *
 * What the player chose last time wins, as long as the game still offers it: a region the
 * editor has since emptied is not one they can be asked about. Failing that, a player who
 * has never chosen starts on the region their browser says they are in, if the game offers
 * it (a phone set to English (Kenya) starts on Kenya), and on Global otherwise. Nothing is
 * guessed beyond that, and the choice is always on screen to change.
 */
export function startingRegion(remembered: Remembered, offered: readonly Offered[], language: string | null | undefined): string {
  const has = (code: string) => offered.some((r) => r.code === code)
  if (remembered === 'global') return ''
  if (remembered && has(remembered)) return remembered
  if (remembered) return '' // chose a region that is not offered now: Global, not a guess
  const fromBrowser = regionOfLanguage(language)
  return fromBrowser && has(fromBrowser) ? fromBrowser : ''
}
