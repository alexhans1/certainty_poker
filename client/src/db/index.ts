// Import the functions you need from the SDKs you need
import {
  addDoc,
  collection,
  doc,
  getFirestore,
  runTransaction,
  Timestamp,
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
import {
  GameUpdate,
  guessUpdate,
  joinUpdate,
  revealUpdate,
} from "./gameUpdates"

const db = getFirestore(app, "certainty-poker")

export default db

// Reads the latest game state and writes the computed update in one
// transaction, so concurrent writes from other players or the server are
// never overwritten with an outdated copy.
const updateLiveGame = async (
  gameId: string,
  computeUpdate: (live: Game) => GameUpdate | null,
) => {
  const ref = doc(db, "games", gameId)
  await runTransaction(db, async (tx) => {
    const snap = await tx.get(ref)
    if (!snap.exists()) throw new Error("Game not found")
    const update = computeUpdate(snap.data() as Game)
    if (update) tx.update(ref, { ...update })
  })
}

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

  // Add the player inside a transaction so that nobody can join a game that
  // has already started.
  await updateLiveGame(gameId, (live) => joinUpdate(live, player))
  onComplete(player.id)
}

export const addGuess = async (
  gameId: string,
  questionRounds: QuestionRound[],
  currentQuestionRound: QuestionRound,
  guess: Guess,
) => {
  const index = questionRounds.indexOf(currentQuestionRound)
  if (index < 0) return
  const questionText = currentQuestionRound.question.question
  await updateLiveGame(gameId, (live) =>
    guessUpdate(live, index, questionText, guess),
  )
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
  const questionRound = getPreviousQuestionRound(game)
  if (!questionRound) {
    return
  }
  const index = game.questionRounds.indexOf(questionRound)
  if (index < 0) return
  const questionText = questionRound.question.question
  await updateLiveGame(game.id, (live) =>
    revealUpdate(live, index, questionText, playerId),
  )
}
