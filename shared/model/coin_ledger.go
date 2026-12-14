package model

import "fmt"

// coinLedger counts only the open pot. Historical pots were already paid out.
// RetiredCoins explicitly accounts for coins withdrawn by leaving players.
func (g *Game) coinLedger() (int, error) {
	if g.RetiredCoins < 0 {
		return 0, fmt.Errorf("negative retired coins")
	}
	total := g.RetiredCoins
	players := map[string]bool{}
	for _, p := range g.Players {
		if p == nil || p.Money < 0 {
			return 0, fmt.Errorf("invalid player balance")
		}
		if players[p.ID] {
			return 0, fmt.Errorf("duplicate player %s", p.ID)
		}
		players[p.ID] = true
		total += p.Money
	}
	for i, q := range g.QuestionRounds {
		if q == nil {
			return 0, fmt.Errorf("nil question round")
		}
		if q.IsOver {
			continue
		}
		if i != len(g.QuestionRounds)-1 || g.IsOver {
			return 0, fmt.Errorf("unexpected unsettled round")
		}
		for _, br := range q.BettingRounds {
			for _, bet := range br.Bets {
				if bet == nil || bet.Amount < 0 || !players[bet.PlayerID] {
					return 0, fmt.Errorf("invalid live bet")
				}
				total += bet.Amount
			}
		}
	}
	return total, nil
}

func (g *Game) checkCoinSupply() error {
	total, err := g.coinLedger()
	if err != nil {
		return err
	}
	if g.CoinSupply > 0 && total != g.CoinSupply {
		return fmt.Errorf("coin conservation violated: expected %d, found %d", g.CoinSupply, total)
	}
	return nil
}
