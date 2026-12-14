package handler

import (
	"context"
	"errors"
	"os"

	"cloud.google.com/go/firestore"
	"github.com/alexhans1/certainty_poker/shared/model"
)

// PlaceBet applies a bet or fold inside a Firestore transaction. actionCount
// is the game's actionCount as seen by the client when the player acted.
func PlaceBet(gameID string, playerID string, amount int, actionCount *int) error {
	if actionCount == nil {
		return &model.RejectedError{Reason: "outdated app: reload the page"}
	}
	ctx := context.Background()
	projectID := os.Getenv("GOOGLE_PROJECT_ID")
	if projectID == "" {
		return errors.New("GOOGLE_PROJECT_ID environment variable is not set")
	}
	client, err := firestore.NewClientWithDatabase(ctx, projectID, "certainty-poker")
	if err != nil {
		return err
	}
	defer client.Close()

	return model.UpdateGame(ctx, client, gameID, func(game *model.Game) error {
		return game.PlaceBet(playerID, amount, *actionCount)
	})
}
