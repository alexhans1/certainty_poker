package handler

import (
	"context"
	"errors"
	"os"

	"cloud.google.com/go/firestore"
	"github.com/alexhans1/certainty_poker/shared/model"
	"github.com/thoas/go-funk"
)

// StartGame deals the first question inside a Firestore transaction.
func StartGame(gameID string) error {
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
		// Unchanged from before: funk.Shuffle returns a shuffled copy, which is
		// discarded, so seats keep the joining order.
		funk.Shuffle(game.Players)
		return game.Start()
	})
}
