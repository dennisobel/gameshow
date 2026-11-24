// The shapes the Go API returns for the back office. Hand-written, like the game's:
// they are the fields this app actually reads. docs/BACKOFFICE.md lists the endpoints.

export type Role = 'player' | 'editor' | 'admin'
/** draft: being written. review: written by the AI, waiting for a person. approved: LIVE,
 *  the only status players are ever asked. retired: archived. */
export type Status = 'draft' | 'review' | 'approved' | 'retired'
export type Difficulty = 'easy' | 'medium' | 'hard' | 'insane'
/** Where a question came from: the starter file, the AI pipeline, or a person. */
export type Source = 'seed' | 'ai' | 'human'
export type Usage = 'fresh' | 'recent' | 'idle'

export interface ApiUser {
  id: string
  email?: string
  displayName: string
  avatar: number
  isGuest: boolean
  role: Role
}

export interface Session {
  user: ApiUser
  accessToken: string
  expiresAt: string
  refreshToken: string
}

export interface CategoryRef {
  slug: string
  name: string
  accent: string
}

export interface PersonRef {
  id: string
  name: string
}

/** One thing wrong with a submission, tied to the field it concerns. */
export interface Problem {
  field: string
  message: string
}

export interface AnswerInput {
  text: string
  points: number
}

export interface QuestionStats {
  /** Rounds played with this question. */
  timesAsked: number
  /** Of those, the ones somebody won. */
  timesSolved: number
  /** Games it was drawn into, played or not. */
  timesServed: number
  lastAskedAt: string | null
}

/** What the AI pipeline recorded about a question it wrote. */
export interface Evidence {
  panelSize: number
  coverage: number
  quality: number
  judge: Record<string, unknown> | null
  generationId: string | null
}

export interface EditorQuestion {
  id: string
  prompt: string
  category: CategoryRef
  region: string
  difficulty: Difficulty
  status: Status
  source: Source
  note: string
  revision: number
  answers: AnswerInput[]
  stats: QuestionStats
  createdAt: string
  createdBy: PersonRef | null
  editedAt: string
  editedBy: PersonRef | null
  evidence?: Evidence
}

export interface ListItem {
  id: string
  prompt: string
  category: CategoryRef
  region: string
  difficulty: Difficulty
  status: Status
  source: Source
  timesAsked: number
  timesSolved: number
  lastAskedAt: string | null
  answerCount: number
  topAnswer: string
  createdAt: string
  editedAt: string
  editedBy: string
}

export interface QuestionPage {
  total: number
  counts: Partial<Record<Status, number>>
  items: ListItem[]
}

export type SortKey = 'edited' | 'created' | 'asked' | 'last_asked' | 'prompt'

export interface QuestionQuery {
  status?: Status[]
  category?: string
  region?: string
  source?: Source
  usage?: Usage
  q?: string
  sort?: SortKey
  order?: 'asc' | 'desc'
  limit?: number
  offset?: number
}

/** What is sent to create or save a question. `revision` is required to save. */
export interface QuestionBody {
  category: string
  prompt: string
  region: string
  difficulty: Difficulty
  status: Status
  note: string
  answers: AnswerInput[]
  revision?: number
}

export interface SimilarQuestion {
  id: string
  prompt: string
  category: string
  region: string
  status: Status
  timesAsked: number
  similarity: number
}

export interface BulkChange {
  status?: Status
  region?: string
  category?: string
  difficulty?: Difficulty
}

export interface BulkResult {
  updated: number
  skipped: { id: string; reason: string }[]
}

export interface RegionCount {
  region: string
  count: number
}

export interface AdminCategory {
  slug: string
  name: string
  tagline: string
  accent: string
  sortOrder: number
  active: boolean
  live: number
  /** The part of `live` a game can ask today: written for everyone. */
  playable: number
  drafts: number
  review: number
  retired: number
}

export interface CategoryChange {
  name?: string
  tagline?: string
  accent?: string
  active?: boolean
}

export interface OverviewTotals {
  live: number
  fresh: number
  drafts: number
  review: number
  retired: number
  added: number
  asked: number
}

export interface CategoryStock {
  slug: string
  name: string
  accent: string
  active: boolean
  live: number
  fresh: number
  drafts: number
  review: number
  askedTotal: number
  asked: number
  regions: Record<string, number>
}

export interface QuestionLine {
  id: string
  prompt: string
  category: string
  region: string
  status: Status
  timesAsked: number
  lastAskedAt: string | null
  createdAt: string
}

export interface Overview {
  windowDays: number
  /** How many live questions a region needs before the game offers it to players. */
  offeredMin: number
  totals: OverviewTotals
  categories: CategoryStock[]
  /** Live questions by region. `offered` says whether players are offered it as a choice. */
  regions: { region: string; live: number; offered: boolean }[]
  activity: { day: string; asked: number }[]
  mostAsked: QuestionLine[]
  recent: QuestionLine[]
  /** Times a question was put to a player, and how many of those the player had played before.
   *  A live round puts its question to two people, so `asked` is not a count of rounds. */
  repeats: { asked: number; repeats: number }
}

export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
    readonly field?: string,
    readonly problems: Problem[] = [],
    readonly existingId?: string,
  ) {
    super(message)
    this.name = 'ApiError'
  }

  /** The server could not be reached at all. */
  get isOffline() {
    return this.status === 0
  }
}
