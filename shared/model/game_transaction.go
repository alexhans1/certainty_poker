package model

import (
	"context"
	"fmt"

	"cloud.google.com/go/firestore"
)

// UpdateGame reads and writes within a single Firestore transaction. The callback
// must not perform external side effects: Firestore may run it more than once.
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
		started := g.HasStarted()
		if started {
			// Existing games predate the ledger. Adopt their current supply; this
			// is not a repair of any corruption that occurred before the upgrade.
			if g.CoinSupply == 0 {
				g.CoinSupply, err = g.coinLedger()
				if err != nil {
					return err
				}
			}
			if err := g.checkCoinSupply(); err != nil {
				return err
			}
		}
		before, err := g.coinLedger()
		if err != nil {
			return err
		}
		if err := mutate(&g); err != nil {
			return err
		}
		if !started && g.HasStarted() {
			g.CoinSupply = before
		}
		if started || g.HasStarted() {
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
		return tx.Set(ref, g.clean())
	})
}
