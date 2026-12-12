package model

import "testing"

func TestLostBetRegression(t *testing.T) {
	// Anonymized reconstruction of the reported incident: 400 starting coins.
	// After an all-in bet: A has 103, B has 0; pot contains 53 + 244.
	g := &Game{CoinSupply: 400, Players: []*Player{{ID: "a", Money: 103}, {ID: "b", Money: 0}, {ID: "c", Money: 0}, {ID: "d", Money: 0}}, QuestionRounds: []*QuestionRound{{BettingRounds: []*BettingRound{{Bets: []*Bet{{PlayerID: "a", Amount: 53}, {PlayerID: "b", Amount: 14}, {PlayerID: "b", Amount: 230}}}}}}}
	if err := g.checkCoinSupply(); err != nil {
		t.Fatal(err)
	}
	// A spectator's stale snapshot erases the last bet, but not the debit.
	g.QuestionRounds[0].BettingRounds[0].Bets = g.QuestionRounds[0].BettingRounds[0].Bets[:2]
	if n, _ := g.coinLedger(); n != 170 {
		t.Fatalf("expected 170, got %d", n)
	}
	if err := g.checkCoinSupply(); err == nil {
		t.Fatal("accepted 230 missing coins")
	}
	// Restore the bet and settle. Historical pots must not be counted twice.
	g.QuestionRounds[0].BettingRounds[0].Bets = append(g.QuestionRounds[0].BettingRounds[0].Bets, &Bet{PlayerID: "b", Amount: 230})
	g.Players[0].Money = 156
	g.Players[1].Money = 244
	g.QuestionRounds[0].IsOver = true
	if err := g.checkCoinSupply(); err != nil {
		t.Fatal(err)
	}
}

func TestRetiredCoinsAndNegativeBalance(t *testing.T) {
	g := &Game{CoinSupply: 400, RetiredCoins: 100, Players: []*Player{{ID: "a", Money: 300}}}
	if err := g.checkCoinSupply(); err != nil {
		t.Fatal(err)
	}
	g.Players[0].Money = -1
	if err := g.checkCoinSupply(); err == nil {
		t.Fatal("negative stack accepted")
	}
}
