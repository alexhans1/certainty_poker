package model

import (
	"context"
	"fmt"
	"math"

	"cloud.google.com/go/firestore"
	"github.com/alexhans1/certainty_poker/shared/helpers"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// CurrentQuestionRound returns the last element of the game's QuestionRounds slice
func (g *Game) CurrentQuestionRound() *QuestionRound {
	if len(g.QuestionRounds) == 0 {
		return nil
	}
	return g.QuestionRounds[len(g.QuestionRounds)-1]
}

// RecentQuestionRound returns the last played question round
// If the game is over then this is the same as the current question round
func (g *Game) RecentQuestionRound() *QuestionRound {
	if g.IsOver {
		return g.QuestionRounds[len(g.QuestionRounds)-1]
	}
	return g.QuestionRounds[len(g.QuestionRounds)-2]
}

// IsFinished returns true if there is only one player left in the game
func (g *Game) IsFinished() bool {
	isOver := len(g.Questions) == len(g.QuestionRounds) || len(g.InPlayers()) <= 1
	g.IsOver = isOver
	return isOver
}

// Dealer returns the dealer player object
func (g *Game) Dealer() *Player {
	return FindPlayer(g.Players, g.DealerID)
}

// Participants returns a slice of all player names
func (g *Game) Participants() []string {
	participants := make([]string, 0)
	for _, player := range g.Players {
		participants = append(participants, player.Name)
	}

	return participants
}

// HasStarted returns true if there are 1 or more question rounds already
func (g *Game) HasStarted() bool {
	return len(g.QuestionRounds) > 0
}

// SmallBlindPlayer returns the dealer player object
func (g *Game) SmallBlindPlayer() *Player {
	return g.Dealer().FindNextInPlayer()
}

// BigBlindPlayer returns the dealer player object
func (g *Game) BigBlindPlayer() *Player {
	return g.SmallBlindPlayer().FindNextInPlayer()
}

// AddNewQuestionRound adds a new question round
func (g *Game) AddNewQuestionRound() {
	question := DrawQuestion(g)

	newQuestionRound := &QuestionRound{
		Question:          question,
		Guesses:           make([]*Guess, 0),
		DeadPlayerGuesses: make([]*Guess, 0),
		BettingRounds:     make([]*BettingRound, 0),
		FoldedPlayerIds:   make([]string, 0),
		Game:              g,
		IsOver:            false,
		IsShowdown:        false,
		RevealedGuesses:   make([]string, 0),
	}
	newQuestionRound.IsOver = false
	g.QuestionRounds = append(g.QuestionRounds, newQuestionRound)

	dealer := g.Dealer()
	if dealer == nil {
		g.DealerID = g.Players[0].ID
	} else {
		g.DealerID = g.Dealer().FindNextInPlayer().ID
	}

	newQuestionRound.AddNewBettingRound()

	newQuestionRound.PlaceBlinds()
}

// AddNewPlayer adds a new player
func (g *Game) AddNewPlayer(name string) *Player {
	newPlayer := &Player{
		ID:     helpers.CreateID(),
		Money:  100,
		Name:   name,
		Game:   g,
		IsDead: false,
	}
	g.Players = append(g.Players, newPlayer)
	return newPlayer
}

// RemovePlayer removes a player. Once the game has started, their stack and
// their bets in the open question round are withdrawn from play and recorded
// in RetiredCoins (they are not paid to the other players).
func (g *Game) RemovePlayer(playerID string) {
	p := g.FindPlayer(playerID)
	if p == nil {
		return
	}
	// Preserve the existing departure rule, but account for withdrawn coins.
	if g.HasStarted() {
		g.RetiredCoins += p.Money
	}
	q := g.CurrentQuestionRound()
	var b *BettingRound
	if q != nil && !q.IsOver && !g.IsOver {
		b = q.CurrentBettingRound()
		for _, br := range q.BettingRounds {
			kept := make([]*Bet, 0, len(br.Bets))
			for _, bet := range br.Bets {
				if bet.PlayerID == playerID {
					g.RetiredCoins += bet.Amount
				} else {
					kept = append(kept, bet)
				}
			}
			br.Bets = kept
		}
		kept := make([]*Guess, 0, len(q.Guesses))
		for _, guess := range q.Guesses {
			if guess.PlayerID != playerID {
				kept = append(kept, guess)
			}
		}
		q.Guesses = kept
	}
	// Capture clockwise seat order before deleting the departing player.
	next := make([]*Player, 0, len(g.Players)-1)
	for i, candidate := range g.Players {
		if candidate.ID == playerID {
			for offset := 1; offset < len(g.Players); offset++ {
				next = append(next, g.Players[(i+offset)%len(g.Players)])
			}
			break
		}
	}
	remaining := make([]*Player, 0, len(next))
	for _, candidate := range g.Players {
		if candidate.ID != playerID {
			remaining = append(remaining, candidate)
		}
	}
	g.Players = remaining
	if g.DealerID == playerID {
		g.DealerID = "unassigned"
		if len(next) > 0 {
			g.DealerID = next[0].ID
		}
		if q != nil && !q.IsOver {
			for _, candidate := range next {
				if !candidate.IsOutGame() {
					g.DealerID = candidate.ID
					break
				}
			}
		}
	}
	if b != nil && b.CurrentPlayer != nil && b.CurrentPlayer.ID == playerID {
		// Hand the turn to the next player who can still bet. If nobody can
		// (everyone left is all-in), give it to the next player still in the
		// pot so that they can send the zero-coin action that ends the round.
		b.CurrentPlayer = nil
		for _, candidate := range next {
			if candidate.IsActionable() {
				b.CurrentPlayer = candidate
				break
			}
		}
		if b.CurrentPlayer == nil {
			for _, candidate := range next {
				if candidate.IsActive() {
					b.CurrentPlayer = candidate
					break
				}
			}
		}
		if b.CurrentPlayer == nil && len(next) > 0 {
			b.CurrentPlayer = next[0]
		}
	}
}

// InPlayers returns the players that are not out of the game
func (g *Game) InPlayers() []*Player {
	inPlayers := make([]*Player, 0)

	for _, player := range g.Players {
		if !player.IsOutGame() {
			inPlayers = append(inPlayers, player)
		}
	}

	return inPlayers
}

// OutPlayers returns the players that are no longer in the game
func (g *Game) OutPlayers() ([]*Player, []string) {
	outPlayers := make([]*Player, 0)
	outPlayerIds := make([]string, 0)

	for _, player := range g.Players {
		if player.IsOutGame() {
			outPlayers = append(outPlayers, player)
			outPlayerIds = append(outPlayerIds, player.ID)
		}
	}

	return outPlayers, outPlayerIds
}

// ActivePlayers returns the players that are in the game and have not folded in current QR
func (g *Game) ActivePlayers() []*Player {
	activePlayers := make([]*Player, 0)

	for _, player := range g.Players {
		if player.IsActive() {
			activePlayers = append(activePlayers, player)
		}
	}

	return activePlayers
}

// ActionablePlayers returns the players that are in the game,
// have not folded in current QR and
// are not all in
func (g *Game) ActionablePlayers() []*Player {
	actionablePlayers := make([]*Player, 0)

	for _, player := range g.Players {
		if player.IsActionable() {
			actionablePlayers = append(actionablePlayers, player)
		}
	}

	return actionablePlayers
}

// PlayerIds returns a slice of all player IDs
func (g *Game) PlayerIds() []string {
	playerIds := make([]string, 0)
	for _, player := range g.Players {
		playerIds = append(playerIds, player.ID)
	}

	return playerIds
}

// SmallBlind returns the amout of the small blind depending on the env variable and the number of question rounds
func (g *Game) SmallBlind() int {
	smallBlind := 1
	doubleEveryNthRound := 4
	numberOfQuestionRounds := len(g.QuestionRounds)
	return smallBlind * int(math.Pow(2, math.Floor(float64(numberOfQuestionRounds-1)/float64(doubleEveryNthRound))))
}

// BigBlind returns two times the small blind
func (g *Game) BigBlind() int {
	return g.SmallBlind() * 2
}

func (g *Game) FindPlayer(id string) *Player {
	for _, player := range g.Players {
		if player.ID == id {
			return player
		}
	}
	return nil
}

// FindGame returns the game with the provided ID
func FindGame(ctx context.Context, client *firestore.Client, id string) (*Game, error) {
	// Reference the document in the "games" collection
	docRef := client.Collection("games").Doc(id)

	// Get the document snapshot
	docSnap, err := docRef.Get(ctx)
	if err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, fmt.Errorf("game with ID %s not found", id)
		}
		return nil, err
	}

	// Parse the document into the Game struct
	var game Game
	if err := docSnap.DataTo(&game); err != nil {
		return nil, err
	}

	// Ensure the ID field is populated (Firestore does not include it automatically)
	game.ID = docSnap.Ref.ID
	game.postProcessFromFirestore()

	return &game, nil
}

func (game *Game) postProcessFromFirestore() {
	// Initialize QuestionRounds if nil
	if game.QuestionRounds == nil {
		game.QuestionRounds = []*QuestionRound{}
	} else {
		// Initialize fields in each QuestionRound
		for _, qr := range game.QuestionRounds {
			if qr.Game == nil {
				qr.Game = game
			}
			if qr.FoldedPlayerIds == nil {
				qr.FoldedPlayerIds = []string{}
			}
			if qr.RevealedGuesses == nil {
				qr.RevealedGuesses = []string{}
			}
			if qr.Guesses == nil {
				qr.Guesses = []*Guess{}
			}
			if qr.DeadPlayerGuesses == nil {
				qr.DeadPlayerGuesses = []*Guess{}
			}
			// Firestore decodes an empty array as nil, which would be written
			// back as null. Keep "settled with no net change" as [] so that it
			// cannot be confused with a missing settlement.
			if qr.IsOver && qr.Results == nil {
				qr.Results = []*QuestionRoundResult{}
			}
			if qr.BettingRounds == nil {
				qr.BettingRounds = []*BettingRound{}
			} else {
				// Initialize fields in each BettingRound
				for _, br := range qr.BettingRounds {
					if br.Bets == nil {
						br.Bets = []*Bet{}
					}
					if br.QuestionRound == nil {
						br.QuestionRound = qr
					}
					if br.CurrentPlayer != nil && br.CurrentPlayer.Game == nil {
						br.CurrentPlayer.Game = game
					}
				}
			}
		}
	}

	// Initialize Players if nil
	if game.Players == nil {
		game.Players = []*Player{}
	} else {
		// Initialize fields in each Player
		for _, player := range game.Players {
			if player.Game == nil {
				player.Game = game
			}
		}
	}

}

// Save overwrites the whole game document outside of a transaction.
//
// Deprecated: concurrent writers can overwrite each other. Use UpdateGame.
func (g *Game) Save(ctx context.Context, client *firestore.Client) error {
	ref := client.Collection("games").Doc(g.ID)
	// Clean the game object to remove circular references
	cleanedGame := g.clean()

	_, err := ref.Set(ctx, cleanedGame)
	return err
}

func (g *Game) clean() *Game {
	// Create a new Game object
	cleanedGame := *g

	// Clean Players
	var cleanedPlayers []*Player
	for _, player := range g.Players {
		cleanedPlayer := *player
		cleanedPlayer.Game = nil // Remove the circular reference
		cleanedPlayers = append(cleanedPlayers, &cleanedPlayer)
	}
	cleanedGame.Players = cleanedPlayers

	// Clean QuestionRounds
	var cleanedQuestionRounds []*QuestionRound
	for _, qr := range g.QuestionRounds {
		cleanedQR := *qr
		cleanedQR.Game = nil // Remove the circular reference

		// Clean BettingRounds within each QuestionRound
		var cleanedBettingRounds []*BettingRound
		for _, br := range qr.BettingRounds {
			cleanedBR := *br
			cleanedBR.QuestionRound = nil // Remove QuestionRound reference
			if br.CurrentPlayer != nil {
				// Copy rather than mutate: CurrentPlayer usually points at a
				// live entry of g.Players.
				currentPlayer := *br.CurrentPlayer
				currentPlayer.Game = nil // Remove the circular reference
				cleanedBR.CurrentPlayer = &currentPlayer
			}
			cleanedBettingRounds = append(cleanedBettingRounds, &cleanedBR)
		}
		cleanedQR.BettingRounds = cleanedBettingRounds

		cleanedQuestionRounds = append(cleanedQuestionRounds, &cleanedQR)
	}
	cleanedGame.QuestionRounds = cleanedQuestionRounds

	return &cleanedGame
}
