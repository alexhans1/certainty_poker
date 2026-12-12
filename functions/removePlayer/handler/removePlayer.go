package handler

import (
	"context"
	"errors"
	"os"

	"cloud.google.com/go/firestore"
	"github.com/alexhans1/certainty_poker/shared/model"
)

func RemovePlayer(gameID, playerID string) (bool, error) {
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
		if game.FindPlayer(playerID) == nil {
			return nil
		}
		game.RemovePlayer(playerID)
		if !game.HasStarted() || game.IsOver {
			return nil
		}
		q := game.CurrentQuestionRound()
		if q.IsOver {
			return nil
		}
		// Removing the final opponent may leave no actionable player. Settle first.
		if len(game.ActivePlayers()) <= 1 || len(game.ActionablePlayers()) == 0 {
			q.IsShowdown = len(game.ActivePlayers()) > 1
			if err := q.DistributePot(); err != nil {
				return err
			}
			if !game.IsFinished() {
				game.AddNewQuestionRound()
			}
			return nil
		}
		b := q.CurrentBettingRound()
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
		}
		return nil
	})
	return err == nil, err
}
