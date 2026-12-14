package removePlayer

import (
	"encoding/json"
	"net/http"

	"github.com/GoogleCloudPlatform/functions-framework-go/functions"
	"github.com/alexhans1/certainty_poker/functions/removePlayer/handler"
	"github.com/alexhans1/certainty_poker/shared/api"
)

type RequestBody struct {
	Data struct {
		GameID   string `json:"gameId"`
		PlayerID string `json:"playerId"`
	} `json:"data"`
}

func init() {
	functions.HTTP("removePlayer", api.NewHttpHandler(httpHandler))
}

func httpHandler(w http.ResponseWriter, r *http.Request) {
	// extract gameId from request body
	var body RequestBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		api.WriteCallableError(w, http.StatusBadRequest, "INVALID_ARGUMENT", "Invalid JSON body")
		return
	}
	defer r.Body.Close()

	err := handler.RemovePlayer(body.Data.GameID, body.Data.PlayerID)
	api.WriteCallableOutcome(w, "removePlayer", err)
}
