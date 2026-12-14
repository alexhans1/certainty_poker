package model

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"testing"
)

// roundTrip imitates a Firestore write and read: the cleaned game is
// serialised, decoded into fresh objects (so CurrentPlayer becomes a copy, as
// it does in Firestore) and post-processed like FindGame/UpdateGame do.
func roundTrip(t testing.TB, g *Game) *Game {
	t.Helper()
	data, err := json.Marshal(g.clean())
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	var out Game
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	out.postProcessFromFirestore()
	return &out
}

// act runs one server action the way UpdateGame does, on a fresh copy of the
// stored state, and returns the new stored state.
func act(t testing.TB, g *Game, mutate func(*Game) error) (*Game, error) {
	t.Helper()
	live := roundTrip(t, g)
	if err := applyMutation(live, mutate); err != nil {
		return g, err
	}
	return live, nil
}

func mustAct(t testing.TB, g *Game, mutate func(*Game) error) *Game {
	t.Helper()
	next, err := act(t, g, mutate)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	return next
}

func bet(playerID string, amount int, g *Game) func(*Game) error {
	count := g.ActionCount
	return func(live *Game) error { return live.PlaceBet(playerID, amount, count) }
}

func numerical(v float64) *Answer { return &Answer{Numerical: &v} }

func guessAll(g *Game, guesses map[string]float64) {
	q := g.CurrentQuestionRound()
	for id, v := range guesses {
		q.Guesses = append(q.Guesses, &Guess{PlayerID: id, Guess: numerical(v)})
	}
}

// settledRounds returns n finished question rounds without bets, so that a
// test game can start at a later question (blinds double every 4 questions).
func settledRounds(n int) []*QuestionRound {
	rounds := make([]*QuestionRound, n)
	for i := range rounds {
		rounds[i] = &QuestionRound{
			Question:      &Question{Type: QuestionTypesNumerical, Question: fmt.Sprint("earlier ", i), Answer: numerical(0)},
			BettingRounds: []*BettingRound{{Bets: []*Bet{}}},
			IsOver:        true,
			Results:       []*QuestionRoundResult{},
		}
	}
	return rounds
}

func questions(n int, typ QuestionTypes) []*Question {
	qs := make([]*Question, n)
	for i := range qs {
		qs[i] = &Question{Type: typ, Question: fmt.Sprint("question ", i), Answer: numerical(1), Alternatives: []string{"w", "x", "y", "z"}}
	}
	return qs
}

// stack is a player's coins including blinds already posted in the open
// question round (the next question is dealt right after a settlement).
func stack(g *Game, playerID string) int {
	n := g.FindPlayer(playerID).Money
	if q := g.CurrentQuestionRound(); q != nil && !q.IsOver {
		n += q.playerBets()[playerID]
	}
	return n
}

func totalCoins(g *Game) int {
	n, err := g.coinLedger()
	if err != nil {
		panic(err)
	}
	return n
}

// Anonymised replay of the reported incident: two players left (156 and 244
// coins), two eliminated players guessing as spectators, both answers correct.
// The 244-coin player's all-in was erased from questionRounds by a stale
// client write while the debit in players remained (230 coins vanished).
func incidentGame(t *testing.T) *Game {
	g := &Game{
		Players: []*Player{
			{ID: "a", Money: 156},
			{ID: "c", Money: 0, IsDead: true},
			{ID: "d", Money: 0, IsDead: true},
			{ID: "b", Money: 244},
		},
		DealerID:       "b",
		Questions:      questions(12, QuestionTypesMultipleChoice),
		QuestionRounds: settledRounds(8),
		CoinSupply:     400,
		RetiredCoins:   0,
	}
	g.postProcessFromFirestore()
	g = mustAct(t, g, func(g *Game) error { g.AddNewQuestionRound(); return nil })
	q := g.CurrentQuestionRound()
	if g.DealerID != "a" || q.CurrentBettingRound().CurrentPlayer.ID != "b" {
		t.Fatalf("unexpected seating: dealer %s, first to act %s", g.DealerID, q.CurrentBettingRound().CurrentPlayer.ID)
	}
	guessAll(g, map[string]float64{"a": 1, "b": 1}) // both correct: a tie
	q.DeadPlayerGuesses = append(q.DeadPlayerGuesses, &Guess{PlayerID: "c", Guess: numerical(2)}, &Guess{PlayerID: "d", Guess: numerical(3)})
	g = mustAct(t, g, bet("b", 10, g)) // b: 4 + 10 = 14
	g = mustAct(t, g, bet("a", 45, g)) // a: 8 + 45 = 53
	return g
}

func TestIncidentAllInTieReturnsBothStakes(t *testing.T) {
	g := incidentGame(t)
	g = mustAct(t, g, bet("b", 230, g)) // b all in: 244 in the pot
	if totalCoins(g) != 400 {
		t.Fatalf("total %d", totalCoins(g))
	}
	g = mustAct(t, g, bet("a", 103, g)) // a calls all in: 156 in the pot
	q := g.QuestionRounds[8]
	if !q.IsOver || !q.IsShowdown {
		t.Fatalf("question not settled: %+v", q)
	}
	if a, b := stack(g, "a"), stack(g, "b"); a != 156 || b != 244 {
		t.Fatalf("got a=%d b=%d, want 156/244", a, b)
	}
	if len(q.Results) != 0 {
		t.Fatalf("tie with equal stakes should have no net results: %+v", q.Results)
	}
	if totalCoins(g) != 400 || len(g.QuestionRounds) != 10 {
		t.Fatalf("total %d, rounds %d", totalCoins(g), len(g.QuestionRounds))
	}
	// A settled round with no net change is stored as [] and stays [] after
	// another write, so it cannot be mistaken for a missing settlement.
	g = roundTrip(t, roundTrip(t, g))
	if g.QuestionRounds[8].Results == nil {
		t.Fatal("results of a settled round decoded as nil")
	}
}

func TestIncidentStaleOverwriteFailsClosed(t *testing.T) {
	g := incidentGame(t)
	stale := roundTrip(t, g) // a spectator's view before b goes all in
	g = mustAct(t, g, bet("b", 230, g))

	// The old addGuess replaced questionRounds with the stale copy (plus a
	// spectator guess) and left players untouched.
	corrupted := roundTrip(t, g)
	corrupted.QuestionRounds = roundTrip(t, stale).QuestionRounds
	for _, q := range corrupted.QuestionRounds {
		q.Game = corrupted
	}
	if n, _ := corrupted.coinLedger(); n != 170 {
		t.Fatalf("expected the incident's 170 coins, got %d", n)
	}
	// In the incident b then passed with 0 coins and the pot was settled
	// without his 230. Now every server action refuses the corrupted state.
	if _, err := act(t, corrupted, func(g *Game) error { return g.PlaceBet("b", 0, g.ActionCount) }); err == nil || IsRejected(err) {
		t.Fatalf("expected a coin conservation failure, got %v", err)
	}
	if _, err := act(t, corrupted, func(g *Game) error { return g.Leave("a") }); err == nil {
		t.Fatal("leaving must not settle a corrupted pot either")
	}
}

func TestEqualAllInTieReturnsStakes(t *testing.T) {
	// Shape of the other affected question: tied guesses, 400 coins in the pot.
	g := &Game{
		Players:        []*Player{{ID: "a", Money: 152}, {ID: "c", IsDead: true}, {ID: "d", IsDead: true}, {ID: "b", Money: 248}},
		DealerID:       "a",
		Questions:      questions(12, QuestionTypesNumerical),
		QuestionRounds: settledRounds(6),
	}
	g.postProcessFromFirestore()
	g = mustAct(t, g, func(g *Game) error { g.AddNewQuestionRound(); return nil })
	guessAll(g, map[string]float64{"a": 5, "b": -3}) // both 4 away from 1
	for i := 0; !g.QuestionRounds[6].IsOver; i++ {
		if i > 10 {
			t.Fatal("question did not finish")
		}
		cur := g.FindPlayer(g.CurrentQuestionRound().CurrentBettingRound().CurrentPlayer.ID)
		g = mustAct(t, g, bet(cur.ID, cur.Money, g))
	}
	if a, b := stack(g, "a"), stack(g, "b"); a != 152 || b != 248 {
		t.Fatalf("got a=%d b=%d", a, b)
	}
}

func TestRepeatedOrStaleBetIsRejected(t *testing.T) {
	g := incidentGame(t)
	repeat := bet("b", 230, g)
	g = mustAct(t, g, repeat)
	before := totalCoins(g)
	if _, err := act(t, g, repeat); !IsRejected(err) {
		t.Fatalf("repeated request accepted or wrong error: %v", err)
	}
	if _, err := act(t, g, func(g *Game) error { return g.PlaceBet("a", 103, g.ActionCount-1) }); !IsRejected(err) {
		t.Fatalf("stale action count accepted: %v", err)
	}
	if totalCoins(g) != before {
		t.Fatal("rejected requests changed the game")
	}
}

func TestBetValidation(t *testing.T) {
	g := incidentGame(t) // b to act, facing 39 to call, 230 behind
	cases := []struct {
		name   string
		player string
		amount int
	}{
		{"out of turn", "a", 39},
		{"spectator", "c", 0},
		{"below call", "b", 10},
		{"check facing a bet", "b", 0},
		{"more than stack", "b", 231},
		{"negative", "b", -5},
	}
	for _, c := range cases {
		if _, err := act(t, g, bet(c.player, c.amount, g)); !IsRejected(err) {
			t.Errorf("%s: got %v", c.name, err)
		}
	}
	// A short all-in below the call amount is allowed.
	g.FindPlayer("b").Money = 20
	g.CoinSupply -= 210
	if _, err := act(t, g, bet("b", 20, g)); err != nil {
		t.Fatalf("short all-in rejected: %v", err)
	}
}

func TestBettingWaitsForAllGuesses(t *testing.T) {
	g := &Game{Players: []*Player{{ID: "a", Money: 100}, {ID: "b", Money: 100}, {ID: "c", Money: 100}}, Questions: questions(3, QuestionTypesNumerical)}
	g.postProcessFromFirestore()
	g = mustAct(t, g, func(g *Game) error { return g.Start() })
	guessAll(g, map[string]float64{"a": 1, "b": 2})
	cur := g.CurrentQuestionRound().CurrentBettingRound().CurrentPlayer.ID
	if _, err := act(t, g, bet(cur, 2, g)); !IsRejected(err) {
		t.Fatalf("bet before all guesses: %v", err)
	}
}

func TestMissingGuessNeverRanksFirst(t *testing.T) {
	g := &Game{Players: []*Player{{ID: "a", Money: 10}, {ID: "b", Money: 10}, {ID: "c", Money: 10}}}
	q := &QuestionRound{Game: g, Question: &Question{Type: QuestionTypesNumerical, Answer: numerical(10)}}
	g.QuestionRounds = []*QuestionRound{q}
	for _, p := range g.Players {
		p.Game = g
	}
	q.BettingRounds = []*BettingRound{{QuestionRound: q, Bets: []*Bet{{PlayerID: "a", Amount: 5}, {PlayerID: "b", Amount: 5}, {PlayerID: "c", Amount: 5}}}}
	q.Guesses = []*Guess{{PlayerID: "a", Guess: numerical(1000)}, {PlayerID: "c", Guess: &Answer{}}} // b: none, c: malformed
	rank := q.Rank()
	if len(rank) != 2 || len(rank[0]) != 1 || rank[0][0] != "a" {
		t.Fatalf("players without a valid guess must rank last: %v", rank)
	}
}

func TestLeavingDuringGuessingDoesNotDecideTheQuestion(t *testing.T) {
	// a and b are all in on the blinds; c leaves before b has guessed. The
	// question must not be decided before b has guessed.
	g := &Game{Players: []*Player{{ID: "c", Money: 100}, {ID: "a", Money: 1}, {ID: "b", Money: 2}}, DealerID: "b", Questions: questions(3, QuestionTypesNumerical)}
	g.postProcessFromFirestore()
	g = mustAct(t, g, func(g *Game) error { g.AddNewQuestionRound(); return nil })
	if g.FindPlayer("a").Money != 0 || g.FindPlayer("b").Money != 0 || g.CurrentQuestionRound().CurrentBettingRound().CurrentPlayer.ID != "c" {
		t.Fatalf("setup: blinds should put a and b all in with c to act: %+v", g.Players)
	}
	guessAll(g, map[string]float64{"a": 1000})
	g = mustAct(t, g, func(g *Game) error { return g.Leave("c") })
	q := g.CurrentQuestionRound()
	if q.IsOver {
		t.Fatal("question settled while a player still had to guess")
	}
	cur := g.FindPlayer(q.CurrentBettingRound().CurrentPlayer.ID)
	if cur == nil || !cur.IsActive() {
		t.Fatalf("turn handed to a player who cannot act: %+v", q.CurrentBettingRound().CurrentPlayer)
	}
	guessAll(g, map[string]float64{"b": 1})
	g = mustAct(t, g, bet(cur.ID, 0, g)) // the all-in player passes; showdown
	if !g.QuestionRounds[0].IsOver || g.FindPlayer("b").Money != 3 || totalCoins(g) != 103 {
		t.Fatalf("b had the better guess and should win the pot: %+v", g.Players)
	}
}

func TestLeaveRetiresCoinsAndFinishedGamesAreReadOnly(t *testing.T) {
	g := &Game{Players: []*Player{{ID: "a", Money: 100}, {ID: "b", Money: 100}, {ID: "c", Money: 100}}, Questions: questions(1, QuestionTypesNumerical)}
	g.postProcessFromFirestore()
	g = mustAct(t, g, func(g *Game) error { return g.Start() })
	if g.CoinSupply != 300 {
		t.Fatalf("supply %d", g.CoinSupply)
	}
	inPot := g.CurrentQuestionRound().playerBets()
	leaver := g.Players[1].ID
	g = mustAct(t, g, func(g *Game) error { return g.Leave(leaver) })
	if g.RetiredCoins != 100 || totalCoins(g) != 300 {
		t.Fatalf("retired %d (bet %d), total %d", g.RetiredCoins, inPot[leaver], totalCoins(g))
	}
	g = mustAct(t, g, func(g *Game) error { return g.Leave(g.Players[0].ID) })
	if !g.IsOver || len(g.Players) != 1 {
		t.Fatalf("game should end with one player: over=%v players=%d", g.IsOver, len(g.Players))
	}
	if _, err := act(t, g, func(g *Game) error { return g.Leave(g.Players[0].ID) }); !errors.Is(err, ErrNoChange) {
		t.Fatalf("leaving a finished game must not write: %v", err)
	}
	if _, err := act(t, g, func(g *Game) error { return g.Leave("nobody") }); !errors.Is(err, ErrNoChange) {
		t.Fatalf("unknown player must not write: %v", err)
	}
}

func TestStartValidation(t *testing.T) {
	one := &Game{Players: []*Player{{ID: "a", Money: 100}}, Questions: questions(1, QuestionTypesNumerical)}
	one.postProcessFromFirestore()
	if _, err := act(t, one, func(g *Game) error { return g.Start() }); !IsRejected(err) {
		t.Fatalf("started with one player: %v", err)
	}
	g := &Game{Players: []*Player{{ID: "a", Money: 100}, {ID: "b", Money: 100}}, Questions: questions(1, QuestionTypesNumerical)}
	g.postProcessFromFirestore()
	g = mustAct(t, g, func(g *Game) error { return g.Start() })
	if _, err := act(t, g, func(g *Game) error { return g.Start() }); !IsRejected(err) {
		t.Fatalf("started twice: %v", err)
	}
}

func TestCleanDoesNotTouchLivePlayers(t *testing.T) {
	g := incidentGame(t)
	live := g.FindPlayer(g.CurrentQuestionRound().CurrentBettingRound().CurrentPlayer.ID)
	g.CurrentQuestionRound().CurrentBettingRound().CurrentPlayer = live
	g.clean()
	if live.Game == nil {
		t.Fatal("clean() cleared Game on a live player")
	}
}

// Random play with the real rules: every action goes through a store round
// trip and the ledger check, departures happen at any time, and earlier
// requests are replayed to imitate double taps and delayed retries.
func TestRandomGamesConserveCoins(t *testing.T) {
	games := 1500
	if testing.Short() {
		games = 200
	}
	for seed := int64(1); seed <= int64(games); seed++ {
		simulateGame(t, seed)
	}
}

type request struct {
	player      string
	amount      int
	actionCount int
}

func simulateGame(t *testing.T, seed int64) {
	rng := rand.New(rand.NewSource(seed))
	fail := func(format string, args ...interface{}) {
		t.Helper()
		t.Fatalf("seed %d: %s", seed, fmt.Sprintf(format, args...))
	}
	g := &Game{DealerID: "unassigned"}
	for i := 0; i < 1+rng.Intn(8); i++ {
		typ := QuestionTypesNumerical
		if rng.Intn(2) == 0 {
			typ = QuestionTypesMultipleChoice
		}
		answer := float64(rng.Intn(4))
		g.Questions = append(g.Questions, &Question{Type: typ, Question: fmt.Sprint("q", i), Answer: numerical(answer), Hints: make([]string, rng.Intn(3)), Alternatives: []string{"w", "x", "y", "z"}})
	}
	for i := 0; i < 2+rng.Intn(5); i++ {
		money := 100
		if rng.Intn(2) == 0 {
			money = 1 + rng.Intn(40) // short stacks: all-in blinds, side pots
		}
		g.Players = append(g.Players, &Player{ID: fmt.Sprint("p", i), Money: money})
	}
	g.postProcessFromFirestore()
	g = mustAct(t, g, func(g *Game) error { return g.Start() })
	supply := g.CoinSupply
	var sent []request

	for step := 0; !g.IsOver; step++ {
		if step > 5000 {
			fail("game did not finish")
		}
		if total := totalCoins(g); total != supply {
			fail("coins %d != supply %d", total, supply)
		}
		q := g.CurrentQuestionRound()
		if rng.Intn(50) == 0 {
			leaver := g.Players[rng.Intn(len(g.Players))].ID
			rounds := len(q.BettingRounds)
			guessing := false // does someone other than the leaver still have to guess?
			for _, p := range g.InPlayers() {
				guessing = guessing || (p.ID != leaver && !hasGuess(q, p.ID))
			}
			remaining := 0
			for _, p := range g.ActivePlayers() {
				if p.ID != leaver {
					remaining++
				}
			}
			next, err := act(t, g, func(g *Game) error { return g.Leave(leaver) })
			if err != nil {
				fail("leave: %v", err)
			}
			nq := next.QuestionRounds[len(g.QuestionRounds)-1]
			if guessing && remaining > 1 && (nq.IsOver || len(nq.BettingRounds) != rounds) {
				fail("a departure during guessing moved the question on")
			}
			g = next
			continue
		}
		missing := ""
		for _, p := range g.InPlayers() {
			if !hasGuess(q, p.ID) {
				missing = p.ID
				break
			}
		}
		if missing != "" {
			q.Guesses = append(q.Guesses, &Guess{PlayerID: missing, Guess: numerical(float64(rng.Intn(4)))})
			continue
		}
		b := q.CurrentBettingRound()
		cur := g.FindPlayer(b.CurrentPlayer.ID)
		if cur == nil || !cur.IsActive() {
			fail("turn held by a player who cannot act: %+v", b.CurrentPlayer)
		}
		toCall := b.AmountToCall() - cur.MoneyInBettingRound()
		amount := 0
		switch r := rng.Intn(10); {
		case cur.Money == 0:
			amount = 0
		case r == 0:
			amount = -1
		case r < 6:
			amount = min(toCall, cur.Money)
		case r < 9 && cur.Money > toCall:
			amount = toCall + 1 + rng.Intn(cur.Money-toCall)
		default:
			amount = cur.Money
		}
		req := request{cur.ID, amount, g.ActionCount}
		bettingRounds, questionRounds := len(q.BettingRounds), len(g.QuestionRounds)
		next, err := act(t, g, func(g *Game) error { return g.PlaceBet(req.player, req.amount, req.actionCount) })
		if err != nil {
			fail("legal action %+v rejected: %v", req, err)
		}
		// A betting round may only close once every player who can still
		// bet has matched the highest bet.
		if len(next.QuestionRounds) != questionRounds || len(next.QuestionRounds[questionRounds-1].BettingRounds) != bettingRounds {
			checkClosedBettingRound(fail, next, questionRounds-1, bettingRounds-1)
		}
		sent = append(sent, req)
		g = next
		if rng.Intn(3) == 0 && !g.IsOver {
			old := sent[rng.Intn(len(sent))]
			if _, err := act(t, g, func(g *Game) error { return g.PlaceBet(old.player, old.amount, old.actionCount) }); err == nil {
				fail("replayed request %+v accepted", old)
			}
		}
	}
	if total := totalCoins(g); total != supply {
		fail("final coins %d != supply %d", total, supply)
	}
}

func hasGuess(q *QuestionRound, playerID string) bool {
	for _, g := range q.Guesses {
		if g.PlayerID == playerID {
			return true
		}
	}
	return false
}

func checkClosedBettingRound(fail func(string, ...interface{}), g *Game, qi, bi int) {
	q := g.QuestionRounds[qi]
	br := q.BettingRounds[bi]
	contributed := map[string]int{}
	highest := 0
	for _, b := range br.Bets {
		contributed[b.PlayerID] += b.Amount
		highest = max(highest, contributed[b.PlayerID])
	}
	bets := q.playerBets()
	stillIn := 0
	for _, p := range g.Players {
		folded := false
		for _, id := range q.FoldedPlayerIds {
			folded = folded || id == p.ID
		}
		if !folded && bets[p.ID] > 0 {
			stillIn++
		}
	}
	if stillIn <= 1 {
		return // everyone else folded
	}
	for _, p := range g.Players {
		folded := false
		for _, id := range q.FoldedPlayerIds {
			folded = folded || id == p.ID
		}
		// Money is the stack after settlement, so only check rounds that
		// did not settle, where Money is still the stack behind the bets.
		if !q.IsOver && !folded && p.Money > 0 && contributed[p.ID] != highest {
			fail("betting round %d/%d closed with %s at %d of %d", qi, bi, p.ID, contributed[p.ID], highest)
		}
	}
}
