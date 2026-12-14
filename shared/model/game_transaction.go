package model

import (
	"context"
	"errors"
	"fmt"

	"cloud.google.com/go/firestore"
)

// UpdateGame reads, mutates and writes a game inside one Firestore transaction,
// so concurrent writers cannot overwrite each other. The callback must not have
// external side effects: Firestore may run it more than once. If it returns
// ErrNoChange, nothing is written and UpdateGame returns nil.
func UpdateGame(ctx context.Context, client *firestore.Client, id string, mutate func(*Game) error) error {
	ref := client.Collection("games").Doc(id)
	return client.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		snap, err := tx.Get(ref)
		if err != nil {
			return err
		}
		var g Game
		if err := snap.DataTo(&g); err != nil {
			return err
		}
		g.ID = snap.Ref.ID
		g.postProcessFromFirestore()
		if err := applyMutation(&g, mutate); err != nil {
			if errors.Is(err, ErrNoChange) {
				return nil
			}
			return err
		}
		return tx.Set(ref, g.clean())
	})
}

// applyMutation runs mutate and enforces the coin ledger before and after it.
// It is the storage-independent core of UpdateGame.
func applyMutation(g *Game, mutate func(*Game) error) error {
	started := g.HasStarted()
	if started && g.CoinSupply == 0 {
		// Games created before the ledger existed adopt their current total.
		// This does not repair anything lost before the upgrade.
		supply, err := g.coinLedger()
		if err != nil {
			return err
		}
		g.CoinSupply = supply
	}
	if started {
		if err := g.checkCoinSupply(); err != nil {
			return err
		}
	}
	before, err := g.coinLedger()
	if err != nil {
		return err
	}
	if err := mutate(g); err != nil {
		return err
	}
	if !started && g.HasStarted() {
		g.CoinSupply = before
	}
	if g.HasStarted() {
		after, err := g.coinLedger()
		if err != nil {
			return err
		}
		if before != after {
			return fmt.Errorf("coin conservation violated: before %d, after %d", before, after)
		}
		if err := g.checkCoinSupply(); err != nil {
			return err
		}
	}
	g.Revision++
	return nil
}
