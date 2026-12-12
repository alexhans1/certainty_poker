package handler

import (
	"context"
	"errors"
	"os"

	"cloud.google.com/go/firestore"
	"github.com/alexhans1/certainty_poker/shared/model"
	"github.com/thoas/go-funk"
)

func StartGame(gameID string) (bool, error) {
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
		if game.HasStarted() || game.IsOver {
			return errors.New("game already started")
		}
		if len(game.Players) < 2 || len(game.Questions) == 0 {
			return errors.New("not enough players or questions")
		}
		funk.Shuffle(game.Players)
		game.AddNewQuestionRound()
		return nil
	})
	return err == nil, err
}
