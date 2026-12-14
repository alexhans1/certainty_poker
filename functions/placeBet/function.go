package placeBet

import (
	"encoding/json"
	"net/http"

	"github.com/GoogleCloudPlatform/functions-framework-go/functions"
	"github.com/alexhans1/certainty_poker/functions/placeBet/handler"
	"github.com/alexhans1/certainty_poker/shared/api"
)

type RequestBody struct {
	Data struct {
		GameID   string `json:"gameId"`
		PlayerID string `json:"playerId"`
		Amount   int    `json:"amount"`
		// ActionCount is the game's actionCount the client saw when the
		// player acted. Requests without it come from an outdated client.
		ActionCount *int `json:"actionCount"`
	} `json:"data"`
}

func init() {
	functions.HTTP("placeBet", api.NewHttpHandler(httpHandler))
}

func httpHandler(w http.ResponseWriter, r *http.Request) {
	// extract gameId, playerId, amount and actionCount from request body
	var body RequestBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		api.WriteCallableError(w, http.StatusBadRequest, "INVALID_ARGUMENT", "Invalid JSON body")
		return
	}
	defer r.Body.Close()

	err := handler.PlaceBet(body.Data.GameID, body.Data.PlayerID, body.Data.Amount, body.Data.ActionCount)
	api.WriteCallableOutcome(w, "placeBet", err)
}
