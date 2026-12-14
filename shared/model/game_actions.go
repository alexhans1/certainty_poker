package model

import "errors"

// RejectedError marks a request that the current game state does not allow:
// a stale or repeated bet, a move out of turn, an invalid amount. Callable
// handlers report it as FAILED_PRECONDITION; the client can ignore it and
// wait for the next snapshot instead of treating it as a crash.
type RejectedError struct {
	Reason string
}

func (e *RejectedError) Error() string { return e.Reason }

func reject(reason string) error { return &RejectedError{Reason: reason} }

// IsRejected reports whether err is a RejectedError.
func IsRejected(err error) bool {
	var r *RejectedError
	return errors.As(err, &r)
}

// ErrNoChange tells UpdateGame that the mutation changed nothing and that the
// document must not be written.
var ErrNoChange = errors.New("no change")

// Start deals the first question. It does not shuffle the seats; callers
// decide on seating before calling it.
func (g *Game) Start() error {
	if g.HasStarted() || g.IsOver {
		return reject("game already started")
	}
	if len(g.Players) < 2 {
		return reject("not enough players to start the game")
	}
	if len(g.Questions) == 0 {
		return reject("game has no questions")
	}
	g.AddNewQuestionRound()
	g.ActionCount++
	return nil
}

// PlaceBet applies a bet, check, call, raise or all-in (amount >= 0) or a fold
// (amount == -1) for the player whose turn it is. actionCount must equal the
// game's ActionCount as seen by the client; any other value means the request
// was based on an outdated state (or was sent twice) and is rejected.
func (g *Game) PlaceBet(playerID string, amount int, actionCount int) error {
	if actionCount != g.ActionCount {
		return reject("stale or repeated betting action; refresh the game")
	}
	if amount < -1 {
		return reject("invalid bet amount")
	}
	q := g.CurrentQuestionRound()
	if g.IsOver || q == nil || q.IsOver || len(q.BettingRounds) == 0 {
		return reject("no open question")
	}
	b := q.CurrentBettingRound()
	player := g.FindPlayer(playerID)
	if player == nil || b.CurrentPlayer == nil || b.CurrentPlayer.ID != playerID {
		return reject("it's not the player's turn")
	}
	if !player.IsActive() {
		return reject("player is no longer in this question round")
	}
	if !q.allInPlayersHaveGuessed() {
		return reject("not all players have submitted their guess yet")
	}
	if player.IsAllIn() {
		// A player can be left holding the turn after going all-in on a
		// blind. The only thing they can do is pass with zero coins.
		if amount != 0 {
			return reject("an all-in player can only pass")
		}
	}
	if amount == -1 {
		q.Fold(playerID)
	} else {
		if amount > player.Money {
			return reject("player does not have enough money to place this bet")
		}
		toCall := b.AmountToCall() - player.MoneyInBettingRound()
		if amount < toCall && amount != player.Money {
			return reject("amount is not enough to call and the player is not all in")
		}
		b.AddBet(&Bet{PlayerID: playerID, Amount: amount}, false)
	}
	g.ActionCount++

	if b.IsFinished() {
		return g.finishBettingRound()
	}
	b.MoveToNextPlayer()
	return nil
}

// Leave removes a player (see RemovePlayer) and moves the game on if the
// departure ends the current betting round or question. Finished games are
// left untouched so that their final state remains a record of the game.
func (g *Game) Leave(playerID string) error {
	if g.FindPlayer(playerID) == nil || g.IsOver {
		return ErrNoChange
	}
	g.RemovePlayer(playerID)
	g.ActionCount++
	if !g.HasStarted() {
		return nil
	}
	q := g.CurrentQuestionRound()
	if q.IsOver {
		return nil
	}
	if len(g.ActivePlayers()) <= 1 {
		// The last remaining player wins the pot; guesses do not matter.
		return g.settle()
	}
	if !q.allInPlayersHaveGuessed() {
		// Betting has not started. Leave the round as it is so that the
		// remaining players can still guess before anything is decided.
		return nil
	}
	if q.CurrentBettingRound().IsFinished() {
		return g.finishBettingRound()
	}
	return nil
}

// finishBettingRound is called once the current betting round is complete:
// it either settles the question or opens the next betting round.
func (g *Game) finishBettingRound() error {
	q := g.CurrentQuestionRound()
	if q.IsFinished() {
		return g.settle()
	}
	q.AddNewBettingRound()
	return nil
}

// settle distributes the pot of the current question and deals the next one
// unless the game is over.
func (g *Game) settle() error {
	q := g.CurrentQuestionRound()
	if len(g.ActivePlayers()) > 1 {
		q.IsShowdown = true
	}
	if err := q.DistributePot(); err != nil {
		return err
	}
	if !g.IsFinished() {
		g.AddNewQuestionRound()
	}
	return nil
}

// allInPlayersHaveGuessed reports whether every player still in the game has
// a guess in this question round.
func (q *QuestionRound) allInPlayersHaveGuessed() bool {
	guessed := make(map[string]bool, len(q.Guesses))
	for _, guess := range q.Guesses {
		guessed[guess.PlayerID] = true
	}
	for _, p := range q.Game.InPlayers() {
		if !guessed[p.ID] {
			return false
		}
	}
	return true
}
