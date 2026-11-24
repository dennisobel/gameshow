// The rules a question has to meet, as the editor shows them while somebody types.
//
// This mirrors apps/api/internal/editorial (question.go). The server is the authority and
// checks again on every save; this exists so a mistake is pointed out as it is made, not
// after the button is pressed. Where the two differ, the server wins, and the editor shows
// whatever it says. No imports from the app: it is plain logic, tested on its own
// (rules.test.ts) with the same cases as the Go package.

export const LIMITS = {
  minPrompt: 12,
  maxPrompt: 140,
  /** Where the AI pipeline's own format gate stops: past it the host takes a while to read. */
  softPrompt: 110,
  maxAnswer: 60,
  /** Past this an answer wraps onto a third line of a button and is cut off on the board. */
  softAnswer: 30,
  minLive: 4,
  maxAnswers: 8,
  maxPoints: 100,
  maxNote: 1000,
} as const

/** Word-processor quotes become plain ones, and every kind of space becomes one space. */
export function tidy(s: string): string {
  return s
    .replace(/[‘’‚‛]/g, "'")
    .replace(/[“”„]/g, '"')
    .split(/\s+/)
    .filter(Boolean)
    .join(' ')
}

/** What decides whether two answers are the same one: case, punctuation and spacing do not. */
export function normalize(s: string): string {
  return s
    .toLowerCase()
    .trim()
    .replace(/'/g, '')
    .replace(/[^\p{L}\p{Nd}]+/gu, ' ')
    .trim()
}

export interface RowDraft {
  /** Stable across edits, so a row keeps its place in the page while its contents change. */
  key: string
  text: string
  /** What was typed. A string, because a half-typed number is not a number yet. */
  points: string
}

export const isBlank = (r: RowDraft) => r.text.trim() === '' && r.points.trim() === ''

/** The points as a whole number, or NaN if what was typed is not one from 1 to 100. */
export function pointsOf(r: RowDraft): number {
  const s = r.points.trim()
  if (!/^\d{1,3}$/.test(s)) return Number.NaN
  const n = Number(s)
  return n >= 1 && n <= LIMITS.maxPoints ? n : Number.NaN
}

/** The board as it will be stored: filled rows, most points first, ties in the order written. */
export function sortedRows(rows: RowDraft[]): RowDraft[] {
  return rows
    .filter((r) => !isBlank(r))
    .map((r, i) => ({ r, i, p: pointsOf(r) }))
    .sort((a, b) => {
      const pa = Number.isNaN(a.p) ? -1 : a.p
      const pb = Number.isNaN(b.p) ? -1 : b.p
      return pb - pa || a.i - b.i
    })
    .map((x) => x.r)
}

export interface Check {
  prompt?: string
  category?: string
  /** About the board as a whole: too many answers, points adding up to more than 100. */
  board?: string
  /** What stops this going live, though it can still be saved as a draft. */
  publish?: string
  /** Keyed by the row's position in the rows that were given. */
  rows: Record<number, { text?: string; points?: string }>
  warnings: string[]
  filled: number
  total: number
  /** Pairs of neighbouring answers on equal points, by position on the sorted board. */
  ties: [number, number][]
  /** Nothing blocks saving a draft. */
  ok: boolean
  /** Nothing blocks going live. */
  publishable: boolean
}

export function checkDraft(d: { prompt: string; category: string; rows: RowDraft[] }): Check {
  const out: Check = { rows: {}, warnings: [], filled: 0, total: 0, ties: [], ok: true, publishable: true }
  const bad = (blocking: boolean) => {
    if (blocking) out.ok = false
    out.publishable = false
  }

  const prompt = tidy(d.prompt)
  const n = [...prompt].length
  if (n === 0) {
    out.prompt = 'Write the question.'
    bad(true)
  } else if (n < LIMITS.minPrompt) {
    out.prompt = 'That is too short to be a question players can answer.'
    bad(true)
  } else if (n > LIMITS.maxPrompt) {
    out.prompt = `That is ${n} characters, and the most a question can be is ${LIMITS.maxPrompt}. The host has to read it aloud.`
    bad(true)
  } else if (n > LIMITS.softPrompt) {
    out.warnings.push(`The question is ${n} characters. Past ${LIMITS.softPrompt}, the host takes a while to read it aloud.`)
  }

  if (!d.category) {
    out.category = 'Choose a category.'
    bad(true)
  }

  const seen = new Map<string, number>()
  d.rows.forEach((r, i) => {
    if (isBlank(r)) return
    out.filled++
    const text = tidy(r.text)
    const len = [...text].length
    const e: { text?: string; points?: string } = {}

    if (len === 0) e.text = 'Write the answer.'
    else if (len > LIMITS.maxAnswer) e.text = `That is ${len} characters; an answer can be at most ${LIMITS.maxAnswer} to fit a button.`
    else {
      const key = normalize(text)
      if (key === '') e.text = 'Use letters or numbers in the answer.'
      else if (seen.has(key)) e.text = `That is the same answer as row ${seen.get(key)! + 1}.`
      else seen.set(key, i)
      if (!e.text && len > LIMITS.softAnswer) {
        out.warnings.push(`“${text}” is ${len} characters. Long answers wrap and are cut off on the board.`)
      }
    }

    const p = pointsOf(r)
    if (Number.isNaN(p)) e.points = `Points must be a whole number from 1 to ${LIMITS.maxPoints}.`
    else out.total += p

    if (e.text || e.points) {
      out.rows[i] = e
      bad(true)
    }
  })

  if (out.filled > LIMITS.maxAnswers) {
    out.board = `A board holds at most ${LIMITS.maxAnswers} answers; this has ${out.filled}.`
    bad(true)
  }
  if (out.total > LIMITS.maxPoints) {
    out.board = `The points add up to ${out.total}. They are people out of ${LIMITS.maxPoints}, so they cannot add up to more than ${LIMITS.maxPoints}.`
    bad(true)
  }

  if (out.filled < LIMITS.minLive) {
    out.publish = `A live question needs at least ${LIMITS.minLive} answers; this has ${out.filled}.`
    out.publishable = false
  }

  const sorted = sortedRows(d.rows)
  for (let i = 1; i < sorted.length; i++) {
    const a = pointsOf(sorted[i - 1])
    const b = pointsOf(sorted[i])
    if (!Number.isNaN(a) && a === b) out.ties.push([i - 1, i])
  }
  return out
}

/**
 * Reads a block of text pasted from a document or a spreadsheet as a list of answers.
 * One answer per line, with the points after it: separated by a tab (a spreadsheet's
 * columns), or by spaces ("Keys 34", "Keys 34%"). A line with no points is just an
 * answer. Returns [] when the text does not look like a list at all.
 */
export function parsePasted(text: string): { text: string; points: string }[] {
  const lines = text
    .split(/\r?\n/)
    .map((l) => l.trim())
    .filter(Boolean)
  if (lines.length < 2 && !/\t/.test(text)) return []

  return lines.map((line) => {
    if (line.includes('\t')) {
      const cells = line.split('\t').map((c) => c.trim())
      const last = cells[cells.length - 1].replace(/%$/, '').trim()
      if (cells.length > 1 && /^\d{1,3}$/.test(last)) return { text: cells.slice(0, -1).filter(Boolean).join(' '), points: last }
      return { text: cells.filter(Boolean).join(' '), points: '' }
    }
    const m = line.match(/^(.*?)[\s]+(\d{1,3})\s*%?$/)
    if (m && m[1].trim()) return { text: m[1].trim(), points: m[2] }
    return { text: line, points: '' }
  })
}
