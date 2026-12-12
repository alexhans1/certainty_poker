package handler

import (
	"context"
	"errors"
	"os"

	"cloud.google.com/go/firestore"
	"github.com/alexhans1/certainty_poker/shared/model"
)

func PlaceBet(gameID, playerID string, amount int, questionIndex, bettingIndex, betCount *int) (bool, error) {
	if questionIndex == nil || bettingIndex == nil || betCount == nil {
		return false, errors.New("refresh the game: missing betting turn token")
	}
	if amount < -1 {
		return false, errors.New("invalid bet amount")
	}
	ctx := context.Background()
	projectID := os.Getenv("GOOGLE_PROJECT_ID")
	if projectID == "" {
		return false, errors.New("GOOGLE_PROJECT_ID not set")
	}
	client, err := firestore.NewClientWithDatabase(ctx, projectID, "certainty-poker")
	if err != nil {
		return false, err
	}
	defer client.Close()
	err = model.UpdateGame(ctx, client, gameID, func(game *model.Game) error {
		q := game.CurrentQuestionRound()
		if game.IsOver || q == nil || q.IsOver {
			return errors.New("no open question")
		}
		if *questionIndex != len(game.QuestionRounds)-1 || *bettingIndex != len(q.BettingRounds)-1 {
			return errors.New("stale betting round")
		}
		b := q.CurrentBettingRound()
		if *betCount != len(b.Bets)+len(q.FoldedPlayerIds) {
			return errors.New("stale or duplicate betting action")
		}
		player := game.FindPlayer(playerID)
		if player == nil || b.CurrentPlayer == nil || b.CurrentPlayer.ID != playerID || !player.IsActive() {
			return errors.New("not an active player's turn")
		}
		guessed := map[string]bool{}
		for _, guess := range q.Guesses {
			guessed[guess.PlayerID] = true
		}
		for _, p := range game.InPlayers() {
			if !guessed[p.ID] {
				return errors.New("not all players have submitted their guess yet")
			}
		}
		if player.IsAllIn() && amount != 0 {
			return errors.New("all-in player cannot bet or fold")
		}
		if amount == -1 {
			q.Fold(playerID)
		} else {
			if amount > player.Money {
				return errors.New("insufficient coins")
			}
			minimum := b.AmountToCall() - player.MoneyInBettingRound()
			if amount < minimum && amount != player.Money {
				return errors.New("bet does not call and is not all-in")
			}
			b.AddBet(&model.Bet{PlayerID: playerID, Amount: amount}, false)
		}
		if b.IsFinished() {
			if q.IsFinished() {
				if err := q.DistributePot(); err != nil {
					return err
				}
				if !game.IsFinished() {
					game.AddNewQuestionRound()
				}
			} else {
				q.AddNewBettingRound()
			}
		} else {
			b.MoveToNextPlayer()
		}
		return nil
	})
	return err == nil, err
}
