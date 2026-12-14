package api

import (
	"encoding/json"
	"log"
	"net/http"

	"github.com/alexhans1/certainty_poker/shared/model"
)

// WriteCallableOutcome writes the callable response for the result of a game
// action: success, a rejected request (HTTP 400, FAILED_PRECONDITION) or an
// unexpected failure (HTTP 500, INTERNAL, also logged).
func WriteCallableOutcome(w http.ResponseWriter, action string, err error) {
	switch {
	case err == nil:
		WriteCallableResult(w)
	case model.IsRejected(err):
		WriteCallableError(w, http.StatusBadRequest, "FAILED_PRECONDITION", err.Error())
	default:
		log.Printf("%s failed: %v", action, err)
		WriteCallableError(w, http.StatusInternalServerError, "INTERNAL", err.Error())
	}
}

// WriteCallableResult writes a successful response in the Firebase callable
// protocol. httpsCallable on the client expects a JSON body with a "data"
// (or "result") field; an empty body is reported as an error.
func WriteCallableResult(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"data": nil})
}

// WriteCallableError writes an error in the Firebase callable protocol, so
// that the client receives a FunctionsError whose code matches status (for
// example "FAILED_PRECONDITION" becomes "functions/failed-precondition") and
// whose message is message.
func WriteCallableError(w http.ResponseWriter, httpStatus int, status string, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(httpStatus)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"error": map[string]string{"status": status, "message": message},
	})
}
