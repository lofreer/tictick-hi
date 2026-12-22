// Authenticator secrets and recovery codes are returned once, only to the enrolling session.
package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/lofreer/tictick-hi/internal/data"
)

func (server *Server) handleMFA(w http.ResponseWriter, r *http.Request, parts []string) {
	action := "status"
	if len(parts) == 4 && contains([]string{"setup", "confirm", "disable"}, parts[3]) {
		action = parts[3]
	} else if len(parts) != 3 {
		writeError(w, http.StatusNotFound, "unknown MFA action")
		return
	}
	method := http.MethodPost
	if action == "status" {
		method = http.MethodGet
	}
	if r.Method != method {
		writeMethodNotAllowed(w, method)
		return
	}
	if !server.validateCSRF(w, r) {
		return
	}
	actor, token, err := server.currentOperator(r)
	if err != nil {
		writeAuthError(w, err)
		return
	}
	if action == "status" {
		status, err := server.repository.GetMFAStatus(r.Context(), actor.ID, token)
		if err != nil {
			writeAuthError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, status)
		return
	}
	var input data.MFARequest
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	if err = readJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid authenticator request")
		return
	}
	input.Code = strings.TrimSpace(input.Code)
	limitKey := "mfa-settings:" + actor.ID
	allowed, err := server.loginLimiter.allow(r.Context(), server.repository, limitKey)
	if err != nil {
		writeAuthError(w, err)
		return
	}
	if !allowed {
		writeError(w, http.StatusTooManyRequests, "too many attempts")
		return
	}
	if action != "confirm" {
		var verified data.Operator
		verified, err = server.repository.AuthenticateOperator(r.Context(), actor.Username, input.CurrentPassword)
		if errors.Is(err, data.ErrUnauthorized) || (err == nil && verified.ID != actor.ID) {
			err = data.ErrMFAInvalid
		}
	}
	var result any = map[string]string{"status": "ok"}
	if err == nil {
		switch action {
		case "setup":
			result, err = server.repository.BeginMFA(r.Context(), actor, token)
		case "confirm":
			err = server.repository.EnableMFA(r.Context(), actor.ID, token, input.Code)
		case "disable":
			err = server.repository.DisableMFA(r.Context(), actor.ID, token, input.Code)
		}
	}
	if errors.Is(err, data.ErrMFAState) {
		writeError(w, http.StatusConflict, "authenticator state changed or setup expired")
		return
	}
	if errors.Is(err, data.ErrMFAInvalid) {
		if err = server.loginLimiter.recordFailure(r.Context(), server.repository, limitKey); err != nil {
			writeAuthError(w, err)
			return
		}
		_ = server.recordAuditEvent(r, actor, "auth.mfa_"+action, "operator", actor.ID, "failure", nil)
		writeError(w, http.StatusForbidden, "invalid password or verification code")
		return
	}
	if err != nil {
		writeAuthError(w, err)
		return
	}
	if action != "setup" {
		if err = server.loginLimiter.recordSuccess(r.Context(), server.repository, limitKey); err != nil {
			writeAuthError(w, err)
			return
		}
	}
	if err = server.recordAuditEvent(r, actor, "auth.mfa_"+action, "operator", actor.ID, "success", nil); err != nil {
		writeAuthError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}
