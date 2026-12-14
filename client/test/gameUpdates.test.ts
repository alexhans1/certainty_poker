// Run with: yarn test (node --experimental-strip-types --test "test/*.test.ts")
// (Node 22.6 or newer; no extra dependencies.)
import assert from "node:assert/strict"
import { test } from "node:test"
import { guessUpdate, joinUpdate, revealUpdate } from "../src/db/gameUpdates.ts"
import type { Game, Guess, QuestionRound } from "../src/interfaces.ts"

const round = (question: string, extra: Partial<QuestionRound> = {}) =>
  ({
    question: { question, type: "NUMERICAL" },
    guesses: [],
    deadPlayerGuesses: [],
    bettingRounds: [{ bets: [] }],
    foldedPlayerIds: [],
    isOver: false,
    isShowdown: false,
    revealedGuesses: [],
    ...extra,
  }) as unknown as QuestionRound

const clone = <T>(value: T): T => JSON.parse(JSON.stringify(value))

// Two players left (a: 156, b: 244), two eliminated spectators (c, d).
const baseGame = (): Game =>
  ({
    id: "game",
    setNames: [],
    questions: [],
    dealerId: "a",
    isOver: false,
    revision: 7,
    actionCount: 3,
    players: [
      { id: "a", name: "A", money: 103 },
      { id: "c", name: "C", money: 0, isDead: true },
      { id: "d", name: "D", money: 0, isDead: true },
      { id: "b", name: "B", money: 230 },
    ],
    questionRounds: [
      round("earlier", { isOver: true }),
      round("current", {
        bettingRounds: [
          {
            bets: [
              { playerId: "b", amount: 4 },
              { playerId: "a", amount: 8 },
              { playerId: "b", amount: 10 },
              { playerId: "a", amount: 45 },
            ],
          },
        ] as unknown as QuestionRound["bettingRounds"],
      }),
    ],
  }) as unknown as Game

const spectatorGuess: Guess = {
  playerId: "c",
  guess: { numerical: 2 },
} as unknown as Guess

test("a spectator guess no longer erases a concurrent all-in", () => {
  const staleView = baseGame() // what the spectator's screen showed
  const live = clone(staleView)
  // Meanwhile the server took b's all-in: 230 coins from b into the pot.
  live.players[3].money = 0
  live.questionRounds[1].bettingRounds[0].bets.push({
    playerId: "b",
    amount: 230,
  })
  live.revision = 8

  // Old addGuess: write the cached rounds plus the guess.
  const oldWrite = clone(staleView.questionRounds)
  oldWrite[1].deadPlayerGuesses.push(spectatorGuess)
  const pot = (rounds: QuestionRound[]) =>
    rounds[1].bettingRounds[0].bets.reduce((sum, b) => sum + b.amount, 0)
  const coins = (rounds: QuestionRound[]) =>
    live.players.reduce((sum, p) => sum + p.money, 0) + pot(rounds)
  assert.equal(coins(oldWrite), 170, "old behaviour loses the 230 coins")

  // New: the update is computed from the live state inside the transaction.
  const update = guessUpdate(live, 1, "current", spectatorGuess)
  assert.ok(update?.questionRounds)
  assert.equal(coins(update.questionRounds), 400)
  assert.deepEqual(update.questionRounds[1].deadPlayerGuesses, [spectatorGuess])
  assert.equal(update.revision, 9)
  assert.equal(update.players, undefined, "never writes balances")
})

test("a late guess cannot land in the next question", () => {
  const live = baseGame()
  live.questionRounds[1].isOver = true
  live.questionRounds.push(round("next"))
  const guess = { playerId: "a", guess: { numerical: 1 } } as Guess
  assert.equal(guessUpdate(live, 1, "current", guess), null)
  assert.equal(guessUpdate(live, 2, "current", guess), null, "wrong question")
})

test("guesses are stored once and routed by the live player state", () => {
  const live = baseGame()
  const guess = { playerId: "a", guess: { numerical: 1 } } as Guess
  const update = guessUpdate(live, 1, "current", guess)
  assert.deepEqual(update?.questionRounds?.[1].guesses, [guess])
  live.questionRounds = update!.questionRounds!
  assert.equal(guessUpdate(live, 1, "current", guess), null, "duplicate")
  // An eliminated player's guess is a spectator guess, even for an old round.
  const late = guessUpdate(live, 0, "earlier", spectatorGuess)
  assert.deepEqual(late?.questionRounds?.[0].deadPlayerGuesses, [
    spectatorGuess,
  ])
  assert.deepEqual(late?.questionRounds?.[0].guesses, [])
  const unknown = { ...spectatorGuess, playerId: "x" }
  assert.equal(guessUpdate(live, 1, "current", unknown), null)
})

test("reveals only apply to finished rounds and only once", () => {
  const live = baseGame()
  assert.equal(revealUpdate(live, 1, "current", "a"), null, "round still open")
  const update = revealUpdate(live, 0, "earlier", "a")
  assert.deepEqual(update?.questionRounds?.[0].revealedGuesses, ["a"])
  live.questionRounds = update!.questionRounds!
  assert.equal(revealUpdate(live, 0, "earlier", "a"), null)
  assert.equal(revealUpdate(live, 0, "earlier", "x"), null, "unknown player")
})

test("players can only join before the game starts", () => {
  const lobby = { ...baseGame(), questionRounds: [], players: [] } as Game
  const player = { id: "e", name: "E", money: 100, isDead: false }
  const update = joinUpdate(lobby, player)
  assert.deepEqual(update?.players, [player])
  assert.equal(joinUpdate({ ...lobby, players: [player] }, player), null)
  assert.throws(() => joinUpdate(baseGame(), player), /already started/)
})
