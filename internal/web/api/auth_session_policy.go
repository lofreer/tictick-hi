// Keep background reads independent from the authenticated interaction deadline.
package api

import (
	"net/http"
	"strconv"
	"time"

	"github.com/lofreer/tictick-hi/internal/data"
)

func (server *Server) handleSessionActivity(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	if !server.validateCSRF(w, r) {
		return
	}
	operator, hash, err := server.currentOperator(r)
	if err != nil {
		writeAuthError(w, err)
		return
	}
	deadline, err := server.repository.TouchOperatorSession(r.Context(), hash, time.Now().UTC())
	if err != nil {
		writeAuthError(w, err)
		return
	}
	operator.SessionExpiresAt = &deadline
	writeJSON(w, http.StatusOK, operator)
}

func (server *Server) handleRevokeOtherSessions(w http.ResponseWriter, r *http.Request) {
	if !server.validateCSRF(w, r) {
		return
	}
	operator, hash, err := server.currentOperator(r)
	if err != nil {
		writeAuthError(w, err)
		return
	}
	count, err := server.repository.DeleteOtherOperatorSessions(r.Context(), operator.ID, hash, time.Now().UTC())
	if err != nil {
		writeAuthError(w, err)
		return
	}
	if err := server.recordAuditEvent(r, operator, "auth.sessions_revoke_others", "operator", operator.ID, "success", map[string]string{"revokedSessionCount": strconv.Itoa(count)}); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, data.OperatorSessionRevokeResult{RevokedSessionCount: count})
}
