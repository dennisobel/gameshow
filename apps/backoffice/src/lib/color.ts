// Category colours. The game draws a category's accent as text and as a dot on a dark
// tile, so a colour that is too dark to read there is a real problem for players, not a
// matter of taste. These helpers let the back office say so before it is saved.

export const isHex = (s: string) => /^#[0-9a-fA-F]{6}$/.test(s)

function channel(c: number): number {
  const s = c / 255
  return s <= 0.04045 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4
}

function luminance(hex: string): number {
  const n = parseInt(hex.slice(1), 16)
  return 0.2126 * channel((n >> 16) & 255) + 0.7152 * channel((n >> 8) & 255) + 0.0722 * channel(n & 255)
}

/** WCAG 2 contrast ratio between two #rrggbb colours. */
export function contrast(a: string, b: string): number {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x)
  return (hi + 0.05) / (lo + 0.05)
}

/** The game's selected category tile: where the accent is read as text. */
export const GAME_TILE = '#251f5c'

/** Below this the accent is hard to read as text on the game's tile. */
export const MIN_ACCENT_CONTRAST = 4.5

/** Bright colours that read well on the game's dark tile (each measured at 4.5:1 or better). */
export const ACCENTS = [
  '#9b7bff',
  '#ff9f43',
  '#2fd6ff',
  '#ff4fa3',
  '#3be38b',
  '#ff7a2f',
  '#ffc940',
  '#ff6b6b',
  '#c792ea',
  '#a3e635',
  '#4dd0e1',
  '#60a5fa',
] as const
