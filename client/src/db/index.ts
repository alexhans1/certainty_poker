// Import the functions you need from the SDKs you need
import {
  addDoc,
  collection,
  doc,
  getFirestore,
  Timestamp,
  runTransaction,
} from "firebase/firestore"
import { v4 } from "uuid"
import countryCodes from "../assets/countryCodes"
import { getPreviousQuestionRound } from "../components/Game/helpers"
import app from "../firebase"
import {
  Game,
  Guess,
  Player,
  Question,
  QuestionRound,
  QuestionTypes,
  Set,
} from "../interfaces"

const db = getFirestore(app, "certainty-poker")

export default db

export const createGame = async (
  selectedSets: Set[],
  onComplete: (gameId: string) => void,
) => {
  const newGame: Omit<Game, "id"> & { ttl: Timestamp } = {
    questionRounds: [],
    revision: 0,
    questions: selectedSets.reduce<Question[]>((acc, set) => {
      return [...acc, ...set.questions]
    }, []),
    isOver: false,
    players: [],
    dealerId: "unassigned",
    setNames: selectedSets.map(({ setName }) => setName),
    ttl: Timestamp.fromMillis(Date.now() + 14 * 24 * 60 * 60 * 1000), // 14 days
  }
  const docRef = await addDoc(collection(db, "games"), newGame)
  onComplete(docRef.id)
}

export const createPlayer = async (
  gameId: string,
  playerName: string,
  onComplete: (playerId: string) => void,
) => {
  const player: Player = {
    id: v4(),
    name: playerName,
    money: 100,
    isDead: false,
  }

  const ref = doc(db, "games", gameId)
  await runTransaction(db, async tx => {
    const snap = await tx.get(ref)
    if (!snap.exists()) throw new Error("Game not found")
    const live = snap.data() as Game
    if (live.isOver || live.questionRounds?.length) throw new Error("Game already started")
    const players = live.players || []
    if (!players.some(p => p.id === player.id)) tx.update(ref, { players: [...players, player], revision: (live.revision || 0) + 1 })
  })
  onComplete(player.id)
}

export const addGuess = async (
  gameId: string,
  questionRounds: QuestionRound[],
  currentQuestionRound: QuestionRound,
  guess: Guess,
  isDeadPlayer: boolean = false,
) => {
  const index = questionRounds.indexOf(currentQuestionRound)
  if (index < 0) throw new Error("Question round not found")
  const ref = doc(db, "games", gameId)
  await runTransaction(db, async tx => {
    const snap = await tx.get(ref)
    if (!snap.exists()) throw new Error("Game not found")
    const live = snap.data() as Game
    const rounds = live.questionRounds || []
    const round = rounds[index]
    const player = live.players.find(p => p.id === guess.playerId)
    if (!round || !player) throw new Error("Question or player not found")
    if (round.question.question !== currentQuestionRound.question.question) throw new Error("Stale question")
    const spectator = !!isDeadPlayer && player.isDead
    if (!spectator && (player.isDead || live.isOver || round.isOver || index !== rounds.length - 1)) return
    const field = spectator ? "deadPlayerGuesses" : "guesses"
    const guesses = round[field] || []
    if (guesses.some(g => g.playerId === guess.playerId)) return
    const updated = [...rounds]
    updated[index] = { ...round, [field]: [...guesses, guess] }
    tx.update(ref, { questionRounds: updated, revision: (live.revision || 0) + 1 })
  })
}

export const uploadQuestions = async (
  questions: Question[],
  setName: string,
  language: keyof typeof countryCodes,
  _isPrivate?: boolean,
) => {
  const newSet: Set = {
    questions: questions.map((q) => {
      if (q.type !== QuestionTypes.MULTIPLE_CHOICE) return q
      ;(q.answer.numerical as number)--
      return q
    }),
    setName,
    language,
  }

  await addDoc(collection(db, "question-sets"), newSet)
}

export const revealGuess = async (game: Game, playerId: string) => {
  const previous = getPreviousQuestionRound(game)
  if (!previous) return
  const index = game.questionRounds.indexOf(previous)
  if (index < 0) return
  const ref = doc(db, "games", game.id)
  await runTransaction(db, async tx => {
    const snap = await tx.get(ref)
    if (!snap.exists()) throw new Error("Game not found")
    const live = snap.data() as Game
    const rounds = live.questionRounds || []
    const round = rounds[index]
    if (!round || !round.isOver || round.question.question !== previous.question.question) return
    if (!live.players.some(p => p.id === playerId)) return
    const revealed = round.revealedGuesses || []
    if (revealed.includes(playerId)) return
    const updated = [...rounds]
    updated[index] = { ...round, revealedGuesses: [...revealed, playerId] }
    tx.update(ref, { questionRounds: updated, revision: (live.revision || 0) + 1 })
  })
}
