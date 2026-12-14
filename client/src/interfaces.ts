export enum QuestionTypes {
  GEO = "GEO",
  NUMERICAL = "NUMERICAL",
  MULTIPLE_CHOICE = "MULTIPLE_CHOICE",
  DATE = "DATE",
}

export enum BettingStates {
  CHECKED = "CHECKED",
  CALLED = "CALLED",
  RAISED = "RAISED",
}

export interface GeoCoordinate {
  latitude: number
  longitude: number
  toleranceRadius?: number
}

export interface Player {
  id: string
  money: number
  name: string
  isDead: boolean
  bettingState?: BettingStates
}

export interface Answer {
  numerical?: number
  geo?: GeoCoordinate
}

export interface Question {
  type: QuestionTypes
  question: string
  answer: Answer
  alternatives?: [string, string, string, string]
  hiddenAlternatives?: string[]
  hints?: string[]
  explanation?: string
}

export interface Guess {
  playerId: Player["id"]
  guess: Answer
  difference?: number
}

interface Bet {
  playerId: Player["id"]
  amount: number
}

export interface BettingRound {
  bets: Bet[]
  currentPlayer: Player
}

interface QuestionRoundResult {
  playerId: Player["id"]
  changeInMoney: number
}

export interface QuestionRound {
  question: Question
  guesses: Guess[]
  deadPlayerGuesses: Guess[]
  bettingRounds: BettingRound[]
  foldedPlayerIds: Player["id"][]
  results?: QuestionRoundResult[]
  isOver: boolean
  isShowdown: boolean
  revealedGuesses: string[]
}

export interface Game {
  // Incremented by every write; used by the security rules to reject blind
  // updates from outdated clients.
  revision?: number
  // Incremented by every server-side action. Bets must echo it.
  actionCount?: number
  id: string
  setNames: string[]
  players: Player[]
  questionRounds: QuestionRound[]
  dealerId: Player["id"]
  questions: Question[]
  isOver: boolean
}

export interface BetInput {
  // The game's actionCount when the player acted; stale bets are rejected.
  actionCount: number
  gameId: Game["id"]
  playerId: Player["id"]
  amount: number
}

export interface GuessInput {
  gameId: Game["id"]
  playerId: Player["id"]
  guess: Answer
}

export interface Set {
  setName: string
  questions: Question[]
  language: string
  isPromotedUntil?: number
}
