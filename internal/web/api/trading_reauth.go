// Require the signed-in operator's password for each live mutation. The
// credential is never part of a task, execution request or audit payload.
package api

import (
	"errors"
	"net/http"

	"github.com/lofreer/tictick-hi/internal/data"
)

type liveConfirmationRequest struct {
	CurrentPassword string `json:"currentPassword"`
}

func (server *Server) confirmLiveOperation(w http.ResponseWriter, r *http.Request, password, action string) bool {
	actor, _, err := server.currentOperator(r)
	if err != nil {
		writeAuthError(w, err)
		return false
	}
	if password == "" {
		writeError(w, http.StatusForbidden, "current password required for live operation")
		return false
	}
	key := "live-confirm|" + actor.ID
	allowed, err := server.loginLimiter.allow(r.Context(), server.repository, key)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return false
	}
	if !allowed {
		writeError(w, http.StatusTooManyRequests, "too many confirmation attempts")
		return false
	}
	verified, err := server.repository.AuthenticateOperator(r.Context(), actor.Username, password)
	if err != nil && !errors.Is(err, data.ErrUnauthorized) {
		writeError(w, http.StatusInternalServerError, err.Error())
		return false
	}
	success := err == nil && verified.ID == actor.ID
	outcome := "failure"
	if success {
		err = server.loginLimiter.recordSuccess(r.Context(), server.repository, key)
		outcome = "success"
	} else {
		err = server.loginLimiter.recordFailure(r.Context(), server.repository, key)
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return false
	}
	if err = server.recordAuditEvent(r, actor, "auth.live_confirmation", "operator", actor.ID, outcome, map[string]string{"operation": action}); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return false
	}
	if !success {
		writeError(w, http.StatusForbidden, "current password is incorrect")
	}
	return success
}
