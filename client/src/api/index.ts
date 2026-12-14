import { getFunctions, httpsCallable } from "firebase/functions"
import app from "../firebase"
import { BetInput } from "../interfaces"

const functions = getFunctions(app, "europe-west3")

const handleError = (error: Error) => {
  if ((error as Error).message === "Response is not valid JSON object.") {
    console.error("error", error)
    return
  }
  // The server rejected an outdated or repeated action (for example a double
  // tap). The game snapshot is already, or will shortly be, up to date, so
  // this is not worth interrupting the game for.
  if ((error as { code?: string }).code === "functions/failed-precondition") {
    console.warn("Action rejected by the server:", error.message)
    return
  }
  throw error
}

const startGameCallable = httpsCallable<{ gameId: string }, void>(
  functions,
  "startGame",
)
export const startGame = async (payload: { gameId: string }) => {
  try {
    await startGameCallable(payload)
  } catch (error) {
    handleError(error as Error)
  }
}

const placeBetCallable = httpsCallable<BetInput, void>(functions, "placeBet")
export const placeBet = async (payload: BetInput) => {
  try {
    await placeBetCallable(payload)
  } catch (error) {
    handleError(error as Error)
  }
}

const removePlayerCallable = httpsCallable<
  { gameId: string; playerId: string },
  void
>(functions, "removePlayer")
export const removePlayer = async (payload: {
  gameId: string
  playerId: string
}) => {
  try {
    await removePlayerCallable(payload)
  } catch (error) {
    handleError(error as Error)
  }
}
