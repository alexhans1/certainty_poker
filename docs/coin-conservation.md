# Coin conservation fix

## What went wrong

In a four-player game (400 coins in total) the players ended with 170 coins
between them. The game document shows where the 230 coins went:

- Two players were left, with 156 and 244 coins, and both picked the right
  answer, so a tie. The 244-coin player went all in (230 more coins). The
  coins left that player's stack (`players`), but the bet is missing from
  `questionRounds`, where the betting round shows the same player to act
  again with the old stack of 230. That player then passed with 0 coins, and
  the tie returned to each player only what was still recorded in the pot
  (53 and 14).
- Eliminated players were guessing as spectators in that round. The web
  client's `addGuess` wrote the whole `questionRounds` array from the
  player's cached snapshot (`updateDoc`). A snapshot from before the all-in
  overwrote the bet, while `players` (not written by `addGuess`) kept the
  debit. `revealGuess` had the same pattern.
- The server also did read-modify-write without a transaction, so two
  server calls could overwrite each other the same way.

An earlier question in the same game also shows `results: null` (a tied
all-in, 152 against 248 coins). It was settled correctly: both players got
their stakes back, and the empty result list came back from Firestore as nil
and was written as `null`.

Independently of this game, the side-pot allocator divided pots with integer
division and dropped the remainder (a tie over an odd pot lost a coin), and it
panicked if money was left that no ranked player could win.

## What changes

Server (`shared/model`, `functions/*`):

- Every game action runs in one Firestore transaction (`model.UpdateGame`).
- A coin ledger is checked before and after every action: player stacks +
  open pot + coins retired by departed players must equal the supply fixed at
  game start (`coinSupply`). A state that does not add up is refused instead
  of being settled, so a lost bet can no longer be paid out silently.
- Side pots are paid in whole coins. Consecutive layers with the same winners
  form one pot; an indivisible coin goes to the tied winner closest to the
  left of the dealer. Wherever the old allocator did not lose coins, it pays
  exactly what the old one paid (checked against a copy of it in the tests).
- Bets carry the game's `actionCount`, which every server action increments.
  Repeated taps, retries and bets based on an outdated screen are rejected.
- The game logic moved from the three handlers into `game_actions.go`
  (`Start`, `PlaceBet`, `Leave`), so it can be tested without Firestore.
- Rejected actions return a callable `FAILED_PRECONDITION` error; success
  returns `{"data": null}` instead of an empty body.

Client:

- `createPlayer`, `addGuess` and `revealGuess` compute their update from the
  latest state inside a Firestore transaction (`src/db/gameUpdates.ts`) and
  only ever write `players` (before the start) or `questionRounds`, plus
  `revision`.
- A rejected bet (`failed-precondition`) is logged instead of crashing the
  game screen; the next snapshot shows the current state.

## Behaviour that changes for players

- A player without a valid guess is ranked last. Before, the error value
  ranked as the best possible guess.
- If a player leaves while others still have to guess, the question is not
  decided until they have guessed (unless only one player is left).
- Leaving keeps the existing rule (the leaver's stack and open bets are taken
  out of play, not paid to others), but the coins are now recorded in
  `retiredCoins`. Whether they should go to the pot instead is a game-design
  question, not part of this fix.
- Leaving a finished game no longer changes its document, so final results
  stay intact.
- Nobody can join a game after it has started.
- A settled question with no net change stores `results: []` instead of
  `null`.
- Unchanged: seats are not shuffled at the start (`funk.Shuffle` returns a
  shuffled copy that is discarded). Left as is to keep this change focused.

## Security rules (not in this repository)

Clients still running the old code write blindly with `updateDoc`. Add the
revision check to every rule that lets clients update `games/{id}` (allow
rules are ORed, so a broader rule without it would still let old clients
through). The Admin SDK used by the functions bypasses the rules. Proposal,
not tested against the deployed rules:

```
function advancesGameRevision() {
  return request.resource.data.revision is int
    && request.resource.data.revision == resource.data.get('revision', 0) + 1;
}
function onlyChanges(keys) {
  return request.resource.data.diff(resource.data).affectedKeys().hasOnly(keys);
}
function isJoin() {
  return resource.data.questionRounds.size() == 0
    && onlyChanges(['players', 'revision'])
    && request.resource.data.players.size() == resource.data.players.size() + 1;
}
function isGuessOrReveal() {
  return resource.data.questionRounds.size() > 0
    && onlyChanges(['questionRounds', 'revision'])
    && request.resource.data.questionRounds.size() == resource.data.questionRounds.size();
}

// in match /games/{gameId}, combined with the existing conditions:
allow update: if <existing conditions> && advancesGameRevision()
  && (isJoin() || isGuessOrReveal());
```

Limit: a modified client could still edit bets inside `questionRounds`. The
ledger check would then block the game rather than lose coins. Moving
guesses and reveals into callable functions would close this completely.

## Rollout

1. Tag the shared module after merging (for example `v0.2.0`).
2. In each `functions/<name>`: `go get github.com/alexhans1/certainty_poker@v0.2.0`
   and `go mod tidy`. Until then the functions do not build against the
   pinned `v0.1.1`. For local work: `go work init . ./functions/placeBet
   ./functions/removePlayer ./functions/startGame` (do not commit `go.work`).
3. Run `go mod tidy` at the root (drops `poker-chip-allocation`).
4. When no game is running: deploy the three functions, then the client,
   then the rules. Old clients get "outdated app: reload the page" when they
   bet.

## Tests

- `go test ./shared/...`: allocator (fixed cases; 20,000 random pots for
  conservation; of 50,000 random pots, the 30,806 the old allocator paid out
  in full get identical payouts), ledger, the two
  affected questions replayed with the real game logic (including the stale
  overwrite, which is now refused), bet validation, replays, departures, and
  1,500 random games with a store round trip and the ledger checked after
  every action.
- `yarn test` in `client/` (Node 22.6+): the update helpers, including the
  stale spectator guess that erased the all-in.
- `TestConcurrentSpectatorGuessAndAllIn` needs a Firestore emulator
  (`FIRESTORE_EMULATOR_HOST`) and is skipped otherwise.
