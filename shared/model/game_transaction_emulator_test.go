package model

import (
	"context"
	"os"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
)

// Run only with an explicitly configured Firestore emulator, never production.
func TestConcurrentSpectatorGuessAndAllIn(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	client, err := firestore.NewClient(ctx, "demo-certainty-poker")
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	ref := client.Collection("games").NewDoc()
	defer ref.Delete(context.Background())
	g := &Game{ID: ref.ID, CoinSupply: 400, Players: []*Player{{ID: "a", Money: 103}, {ID: "b", Money: 230}, {ID: "spectator", IsDead: true}, {ID: "d", IsDead: true}}, QuestionRounds: []*QuestionRound{{BettingRounds: []*BettingRound{{Bets: []*Bet{{PlayerID: "a", Amount: 53}, {PlayerID: "b", Amount: 14}}, CurrentPlayer: &Player{ID: "b", Money: 230}}}}}}
	if _, err := ref.Set(ctx, g); err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	done := make(chan error, 2)
	go func() {
		<-start
		done <- UpdateGame(ctx, client, ref.ID, func(game *Game) error {
			game.FindPlayer("b").Money -= 230
			b := game.CurrentQuestionRound().CurrentBettingRound()
			b.Bets = append(b.Bets, &Bet{PlayerID: "b", Amount: 230})
			return nil
		})
	}()
	go func() {
		<-start
		done <- client.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
			snap, err := tx.Get(ref)
			if err != nil {
				return err
			}
			var live Game
			if err := snap.DataTo(&live); err != nil {
				return err
			}
			q := live.QuestionRounds[0]
			n := float64(1)
			q.DeadPlayerGuesses = append(q.DeadPlayerGuesses, &Guess{PlayerID: "spectator", Guess: &Answer{Numerical: &n}})
			return tx.Update(ref, []firestore.Update{{Path: "questionRounds", Value: live.QuestionRounds}, {Path: "revision", Value: live.Revision + 1}})
		})
	}()
	close(start)
	for i := 0; i < 2; i++ {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	actual, err := FindGame(ctx, client, ref.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := actual.checkCoinSupply(); err != nil {
		t.Fatal(err)
	}
	q := actual.CurrentQuestionRound()
	if len(q.DeadPlayerGuesses) != 1 || len(q.CurrentBettingRound().Bets) != 3 || actual.FindPlayer("b").Money != 0 || actual.Revision != 2 {
		t.Fatalf("lost update: %+v", actual)
	}
}
