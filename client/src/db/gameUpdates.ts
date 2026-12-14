// Pure helpers that compute client-side game updates from the latest game
// state read inside a Firestore transaction. They never start from a cached
// snapshot, so they cannot write back an outdated copy of questionRounds
// (which is how a bet already taken from a player's stack was once erased).
// Each returns the fields to update, or null when there is nothing to write.
import type { Game, Guess, Player, QuestionRound } from "../interfaces.ts"

export interface GameUpdate {
  players?: Player[]
  questionRounds?: QuestionRound[]
  revision: number
}

const nextRevision = (live: Game) => (live.revision ?? 0) + 1

export const joinUpdate = (live: Game, player: Player): GameUpdate | null => {
  if (live.isOver || live.questionRounds?.length) {
    throw new Error("The game has already started")
  }
  const players = live.players ?? []
  if (players.some((p) => p.id === player.id)) return null
  return { players: [...players, player], revision: nextRevision(live) }
}

// roundIndex and questionText identify the round the player answered. A guess
// from a player still in the game only counts for the open round; eliminated
// players' guesses are kept separately as spectator guesses.
export const guessUpdate = (
  live: Game,
  roundIndex: number,
  questionText: string,
  guess: Guess,
): GameUpdate | null => {
  const rounds = live.questionRounds ?? []
  const round = rounds[roundIndex]
  const player = live.players?.find((p) => p.id === guess.playerId)
  if (!round || !player || round.question.question !== questionText) {
    return null
  }
  const spectator = !!player.isDead
  if (
    !spectator &&
    (live.isOver || round.isOver || roundIndex !== rounds.length - 1)
  ) {
    return null
  }
  const field = spectator ? "deadPlayerGuesses" : "guesses"
  const guesses = round[field] ?? []
  if (guesses.some((g) => g.playerId === guess.playerId)) return null
  const updated = [...rounds]
  updated[roundIndex] = { ...round, [field]: [...guesses, guess] }
  return { questionRounds: updated, revision: nextRevision(live) }
}

export const revealUpdate = (
  live: Game,
  roundIndex: number,
  questionText: string,
  playerId: string,
): GameUpdate | null => {
  const rounds = live.questionRounds ?? []
  const round = rounds[roundIndex]
  if (!round || !round.isOver || round.question.question !== questionText) {
    return null
  }
  if (!live.players?.some((p) => p.id === playerId)) return null
  const revealed = round.revealedGuesses ?? []
  if (revealed.includes(playerId)) return null
  const updated = [...rounds]
  updated[roundIndex] = { ...round, revealedGuesses: [...revealed, playerId] }
  return { questionRounds: updated, revision: nextRevision(live) }
}
