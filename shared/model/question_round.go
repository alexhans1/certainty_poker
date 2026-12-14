package model

import (
	"errors"
	"math"
	"sort"

	"github.com/alexhans1/certainty_poker/shared/helpers"
)

// CurrentBettingRound returns the last element of the game's QuestionRounds slice
func (q *QuestionRound) CurrentBettingRound() *BettingRound {
	return q.BettingRounds[len(q.BettingRounds)-1]
}

func (q *QuestionRound) guessDeviation(playerID string) (float64, error) {
	if q.Question == nil || q.Question.Answer == nil {
		return -1, errors.New("question has no answer")
	}
	for _, guess := range q.Guesses {
		if guess.PlayerID == playerID {
			if guess.Guess == nil {
				return -1, errors.New("empty guess")
			}
			if q.Question.Type == QuestionTypesNumerical ||
				q.Question.Type == QuestionTypesDate {
				if guess.Guess.Numerical == nil || q.Question.Answer.Numerical == nil {
					return -1, errors.New("malformed numerical guess")
				}
				return math.Abs(*q.Question.Answer.Numerical - *guess.Guess.Numerical), nil
			}
			if q.Question.Type == QuestionTypesGeo {
				if guess.Guess.Geo == nil || q.Question.Answer.Geo == nil {
					return -1, errors.New("malformed geo guess")
				}
				dist := guess.GetGeoDistance(q.Question.Answer)
				return dist, nil
			}
			if q.Question.Type == QuestionTypesMultipleChoice {
				if guess.Guess.Numerical == nil || q.Question.Answer.Numerical == nil {
					return -1, errors.New("malformed multiple choice guess")
				}
				if *guess.Guess.Numerical == *q.Question.Answer.Numerical {
					return 0, nil
				}
				return 1, nil
			}
			return -1, errors.New("invalid question type")
		}
	}
	return -1, errors.New("player not found in QuestionRound")
}

func (q *QuestionRound) playerBets() map[string]int {
	m := make(map[string]int)
	for _, bettingRound := range q.BettingRounds {
		for _, bet := range bettingRound.Bets {
			if _, ok := m[bet.PlayerID]; ok {
				m[bet.PlayerID] += bet.Amount
			} else {
				m[bet.PlayerID] = bet.Amount
			}
		}
	}

	return m
}

// Rank determines who has won the question round. Players are grouped by
// equal deviation, best first. A player without a valid guess is ranked
// behind every player with one (previously the error value -1 ranked as the
// best possible guess).
func (q *QuestionRound) Rank() [][]string {
	activePlayers := q.Game.ActivePlayers()

	if len(activePlayers) == 1 {
		return [][]string{{activePlayers[0].ID}}
	}

	type scored struct {
		id        string
		deviation float64
	}
	valid := make([]scored, 0, len(activePlayers))
	invalid := make([]string, 0)
	for _, player := range activePlayers {
		deviation, err := q.guessDeviation(player.ID)
		if err != nil || math.IsNaN(deviation) {
			invalid = append(invalid, player.ID)
			continue
		}
		valid = append(valid, scored{player.ID, deviation})
	}
	sort.SliceStable(valid, func(i, j int) bool {
		return valid[i].deviation < valid[j].deviation
	})

	ranks := make([][]string, 0)
	for i, s := range valid {
		if i > 0 && valid[i-1].deviation == s.deviation {
			ranks[len(ranks)-1] = append(ranks[len(ranks)-1], s.id)
		} else {
			ranks = append(ranks, []string{s.id})
		}
	}
	if len(invalid) > 0 {
		ranks = append(ranks, invalid)
	}

	return ranks
}

// DistributePot determines winner(s), allocates money accordingly
func (q *QuestionRound) DistributePot() error {
	if q.IsOver {
		return errors.New("pot already distributed")
	}
	bets := q.playerBets()
	order := make([]string, 0, len(q.Game.Players))
	for i, p := range q.Game.Players {
		if p.ID == q.Game.DealerID {
			for offset := 1; offset <= len(q.Game.Players); offset++ {
				order = append(order, q.Game.Players[(i+offset)%len(q.Game.Players)].ID)
			}
			break
		}
	}
	winnings := allocateWholeCoins(q.Rank(), bets, order)
	totalBet, totalPaid := 0, 0
	for id, n := range bets {
		if n < 0 || q.Game.FindPlayer(id) == nil {
			return errors.New("invalid pot contribution")
		}
		totalBet += n
	}
	for id, n := range winnings {
		if n < 0 || q.Game.FindPlayer(id) == nil {
			return errors.New("invalid payout")
		}
		totalPaid += n
	}
	if totalBet != totalPaid {
		return errors.New("pot allocation does not conserve coins")
	}
	q.Results = make([]*QuestionRoundResult, 0)
	for _, p := range q.Game.Players {
		amount := winnings[p.ID]
		if delta := amount - bets[p.ID]; delta != 0 {
			q.Results = append(q.Results, &QuestionRoundResult{PlayerID: p.ID, ChangeInMoney: delta})
		}
		p.Money += amount
		if p.Money > 0 {
			p.IsDead = false
		}
	}
	q.IsOver = true
	return nil
}

// Fold adds a player to the FoldedPlayerId List of the question round
func (q *QuestionRound) Fold(playerID string) {
	if !helpers.ContainsString(q.FoldedPlayerIds, playerID) {
		q.FoldedPlayerIds = append(q.FoldedPlayerIds, playerID)
	}
}

// IsFinished returns true if the current betting
// round is finished and all hints are already revealed
// or all players are all in or only one player is still active
// WARNING: this assumes the the current betting round is also finished
func (q *QuestionRound) IsFinished() bool {
	activePlayers := q.Game.ActivePlayers()
	if len(activePlayers) <= 1 {
		return true
	}
	actionablePlayers := q.Game.ActionablePlayers()
	if len(actionablePlayers) <= 1 {
		q.IsShowdown = true
		return true
	}
	if (q.Question.Type == QuestionTypesMultipleChoice && len(q.BettingRounds) > 3) ||
		(q.Question.Type != QuestionTypesMultipleChoice && len(q.BettingRounds) > len(q.Question.Hints)+1) {
		q.IsShowdown = true
		return true
	}
	return false
}

// AddNewBettingRound adds a new betting round
func (q *QuestionRound) AddNewBettingRound() {
	newBettingRound := &BettingRound{
		Bets:          make([]*Bet, 0),
		CurrentPlayer: nil,
		QuestionRound: q,
	}

	if q.Question.Type == QuestionTypesMultipleChoice &&
		len(q.BettingRounds) >= 1 &&
		len(q.BettingRounds) <= 2 &&
		len(q.Question.Hints) < len(q.BettingRounds) {
		q.Question.HiddenAlternatives = append(q.Question.HiddenAlternatives, q.Question.GetHiddenAlternative())
	}

	newBettingRound.Start()

	q.BettingRounds = append(q.BettingRounds, newBettingRound)
}

// PlaceBlinds places the small and big blind of the QR
func (q *QuestionRound) PlaceBlinds() {
	dealer := q.Game.Dealer()
	q.CurrentBettingRound().AddBet(&Bet{
		PlayerID: dealer.FindNextInPlayer().ID,
		Amount:   q.Game.SmallBlind(),
	}, true)
	q.CurrentBettingRound().AddBet(&Bet{
		PlayerID: dealer.FindNextInPlayer().FindNextInPlayer().ID,
		Amount:   q.Game.BigBlind(),
	}, true)
}
