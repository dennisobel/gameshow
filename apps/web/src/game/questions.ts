// The shape of a question as the screens receive it. The questions themselves
// come from the server, one round at a time; nothing is bundled here.

/** One slot on the board. */
export interface Answer {
  /** Empty until the slot is turned over. */
  text: string
  points: number
}

export interface Question {
  id: string
  prompt: string
  answers: Answer[]
}

export type RoundKind = 'normal' | 'double' | 'final' | 'sudden'

export interface RoundDef {
  kind: RoundKind
  multiplier: number
  seconds: number
  question: Question
}

export const SHOW_NAME = 'On The Board'
export const HOST_NAME = 'Nova'
