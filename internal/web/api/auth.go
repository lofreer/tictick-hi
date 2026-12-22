package api

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/lofreer/tictick-hi/internal/core"
	"github.com/lofreer/tictick-hi/internal/data"
)

const (
	sessionContextChangeAuditAction      = "auth.session_context_change"
	sessionContextChangeAuditRecentLimit = 100
	sessionContextChangeAuditCooldown    = 24 * time.Hour
)

func (server *Server) handleAuth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	parts := pathParts(r.URL.Path)
	if len(parts) < 3 || parts[0] != "api" || parts[1] != "auth" {
		writeError(w, http.StatusNotFound, "auth route not found")
		return
	}

	switch {
	case parts[2] == "mfa":
		server.handleMFA(w, r, parts)
	case len(parts) == 3 && parts[2] == "login":
		if r.Method != http.MethodPost {
			writeMethodNotAllowed(w, http.MethodPost)
			return
		}
		server.handleLogin(w, r)
	case len(parts) == 3 && parts[2] == "me":
		if r.Method != http.MethodGet {
			writeMethodNotAllowed(w, http.MethodGet)
			return
		}
		server.handleCurrentOperator(w, r)
	case len(parts) == 3 && parts[2] == "logout":
		if r.Method != http.MethodPost {
			writeMethodNotAllowed(w, http.MethodPost)
			return
		}
		server.handleLogout(w, r)
	case len(parts) == 3 && parts[2] == "password":
		if r.Method != http.MethodPost {
			writeMethodNotAllowed(w, http.MethodPost)
			return
		}
		server.handleChangeOperatorPassword(w, r)
	case len(parts) == 3 && parts[2] == "activity":
		server.handleSessionActivity(w, r)
	case len(parts) == 3 && parts[2] == "sessions" && r.Method == http.MethodDelete:
		server.handleRevokeOtherSessions(w, r)
	case len(parts) == 3 && parts[2] == "sessions":
		if r.Method != http.MethodGet {
			writeMethodNotAllowed(w, http.MethodGet, http.MethodDelete)
			return
		}
		server.handleListOperatorSessions(w, r)
	case len(parts) == 4 && parts[2] == "sessions":
		if r.Method != http.MethodDelete {
			writeMethodNotAllowed(w, http.MethodDelete)
			return
		}
		server.handleDeleteOperatorSession(w, r, parts[3])
	default:
		writeError(w, http.StatusNotFound, "auth route not found")
	}
}

func (server *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	var request data.LoginRequest
	if err := readJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(request.Username) == "" || strings.TrimSpace(request.Password) == "" {
		writeError(w, http.StatusBadRequest, "username and password are required")
		return
	}

	limitKey := server.loginLimitKey(r, request.Username)
	allowed, err := server.loginLimiter.allow(r.Context(), server.repository, limitKey)
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("check login rate limit: %w", err).Error())
		return
	}
	if !allowed {
		_ = server.recordAnonymousAuditEvent(r, "auth.login", "operator", request.Username, "failure", map[string]string{
			"reason": "rate_limited",
		})
		writeError(w, http.StatusTooManyRequests, "too many login attempts")
		return
	}
	operator, err := server.repository.AuthenticateOperator(
		r.Context(),
		request.Username,
		request.Password,
	)
	if err != nil {
		if limitErr := server.loginLimiter.recordFailure(r.Context(), server.repository, limitKey); limitErr != nil {
			writeError(w, http.StatusInternalServerError, fmt.Errorf("record login failure: %w", limitErr).Error())
			return
		}
		_ = server.recordAnonymousAuditEvent(r, "auth.login", "operator", request.Username, "failure", map[string]string{
			"reason": "unauthorized",
		})
		writeAuthError(w, err)
		return
	}
	token, tokenHash, err := newSessionToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	sessionID, err := core.NewPrefixedID("os")
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	csrfToken, err := newCSRFToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("generate csrf token: %w", err).Error())
		return
	}
	now := time.Now().UTC()
	expiresAt := now.Add(server.sessionTTL)
	deadline := data.SessionDeadline(expiresAt, now)
	operator.SessionExpiresAt = &deadline
	var previous string
	if cookie, err := r.Cookie(sessionCookieName); err == nil && cookie.Value != "" {
		previous = sessionTokenHash(cookie.Value)
	}
	err = server.repository.CreateOperatorSession(r.Context(), data.OperatorSession{
		ID:                sessionID,
		PreviousTokenHash: previous,
		VerificationCode:  request.VerificationCode,
		OperatorID:        operator.ID,
		TokenHash:         tokenHash,
		RemoteAddr:        sessionContextValue(clientAddress(r)),
		UserAgent:         sessionContextValue(r.UserAgent()),
		ExpiresAt:         expiresAt,
	})
	if errors.Is(err, data.ErrMFARequired) {
		writeAPIError(w, http.StatusUnauthorized, apiErrorMFARequired, "verification code required")
		return
	}
	if errors.Is(err, data.ErrMFAInvalid) {
		if limitErr := server.loginLimiter.recordFailure(r.Context(), server.repository, limitKey); limitErr != nil {
			writeAuthError(w, limitErr)
			return
		}
		_ = server.recordAuditEvent(r, operator, "auth.login", "operator", operator.ID, "failure", map[string]string{"reason": "mfa_invalid"})
		writeAPIError(w, http.StatusUnauthorized, apiErrorMFAInvalid, "invalid verification code")
		return
	}
	if err != nil {
		writeAuthError(w, err)
		return
	}
	if err := server.loginLimiter.recordSuccess(r.Context(), server.repository, limitKey); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("clear login rate limit: %w", err).Error())
		return
	}

	if err := server.recordAuditEvent(r, operator, "auth.login", "operator", operator.ID, "success", map[string]string{
		"sessionId": sessionID,
	}); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	server.setSessionCookie(w, token, expiresAt)
	server.setCSRFCookie(w, csrfToken, expiresAt)
	writeJSON(w, http.StatusOK, operator)
}

func (server *Server) handleChangeOperatorPassword(w http.ResponseWriter, r *http.Request) {
	if !server.validateCSRF(w, r) {
		return
	}
	operator, tokenHash, err := server.currentOperator(r)
	if err != nil {
		writeAuthError(w, err)
		return
	}
	var request data.ChangeOperatorPasswordRequest
	if err := readJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(request.CurrentPassword) == "" || strings.TrimSpace(request.NewPassword) == "" {
		if !server.recordPasswordChangeFailure(w, r, operator, "invalid_request") {
			return
		}
		writeError(w, http.StatusBadRequest, "current password and new password are required")
		return
	}
	if err := data.ValidateOperatorPasswordForUsername(operator.Username, request.NewPassword); err != nil {
		if !server.recordPasswordChangeFailure(w, r, operator, "password_policy") {
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	revokedSessionCount, err := server.repository.ChangeOperatorPassword(
		r.Context(),
		operator.ID,
		tokenHash,
		request.CurrentPassword,
		request.NewPassword,
	)
	if err != nil {
		if errors.Is(err, data.ErrUnauthorized) {
			if !server.recordPasswordChangeFailure(w, r, operator, "invalid_current_password") {
				return
			}
			writeAuthError(w, err)
			return
		}
		if code, ok := data.DomainErrorCode(err); ok && code == data.ErrorCodeOperatorPasswordReused {
			if !server.recordPasswordChangeFailure(w, r, operator, "password_history") {
				return
			}
			writeStoreError(w, err)
			return
		}
		if !server.recordPasswordChangeFailure(w, r, operator, "store_failure") {
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := server.recordAuditEvent(r, operator, "auth.password_change", "operator", operator.ID, "success", map[string]string{
		"revokedSessionCount": strconv.Itoa(revokedSessionCount),
	}); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, data.ChangeOperatorPasswordResult{
		Status:              "ok",
		RevokedSessionCount: revokedSessionCount,
	})
}

func (server *Server) recordPasswordChangeFailure(
	w http.ResponseWriter,
	r *http.Request,
	operator data.Operator,
	reason string,
) bool {
	if err := server.recordAuditEvent(r, operator, "auth.password_change", "operator", operator.ID, "failure", map[string]string{
		"reason": reason,
	}); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return false
	}
	return true
}

func (server *Server) handleListOperatorSessions(w http.ResponseWriter, r *http.Request) {
	operator, tokenHash, err := server.currentOperator(r)
	if err != nil {
		writeAuthError(w, err)
		return
	}
	now := time.Now().UTC()
	sessions, err := server.repository.ListOperatorSessions(r.Context(), operator.ID, tokenHash, now)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	changedSession, changed := markCurrentSessionContextChanges(sessions, clientAddress(r), r.UserAgent())
	if changed {
		metadata := sessionContextChangeAuditMetadata(changedSession)
		if server.shouldRecordSessionContextChangeAudit(r, changedSession.ID, metadata, now) {
			_ = server.recordAuditEvent(r, operator, sessionContextChangeAuditAction, "operator_session", changedSession.ID, "warning", metadata)
		}
	}
	writeJSON(w, http.StatusOK, sessions)
}

func sessionContextChangeAuditMetadata(session data.OperatorSession) map[string]string {
	return map[string]string{
		"remoteAddrChanged": strconv.FormatBool(session.RemoteAddrChanged),
		"userAgentChanged":  strconv.FormatBool(session.UserAgentChanged),
	}
}

func (server *Server) shouldRecordSessionContextChangeAudit(
	r *http.Request,
	sessionID string,
	metadata map[string]string,
	now time.Time,
) bool {
	page, err := server.repository.ListAuditEventPage(r.Context(), data.AuditEventListQuery{
		Limit: sessionContextChangeAuditRecentLimit,
	})
	if err != nil {
		return true
	}
	cutoff := now.UTC().Add(-sessionContextChangeAuditCooldown)
	for _, event := range page.Events {
		if event.CreatedAt.Before(cutoff) ||
			event.Action != sessionContextChangeAuditAction ||
			event.ResourceType != "operator_session" ||
			event.ResourceID != sessionID ||
			event.Outcome != "warning" {
			continue
		}
		if event.Metadata["remoteAddrChanged"] == metadata["remoteAddrChanged"] &&
			event.Metadata["userAgentChanged"] == metadata["userAgentChanged"] {
			return false
		}
	}
	return true
}

func markCurrentSessionContextChanges(sessions []data.OperatorSession, remoteAddr string, userAgent string) (data.OperatorSession, bool) {
	remoteAddr = sessionContextValue(remoteAddr)
	userAgent = sessionContextValue(userAgent)
	for index := range sessions {
		if !sessions[index].Current {
			continue
		}
		sessions[index].RemoteAddrChanged = sessions[index].RemoteAddr != "" &&
			remoteAddr != "" &&
			sessions[index].RemoteAddr != remoteAddr
		sessions[index].UserAgentChanged = sessions[index].UserAgent != "" &&
			userAgent != "" &&
			sessions[index].UserAgent != userAgent
		return sessions[index], sessions[index].RemoteAddrChanged || sessions[index].UserAgentChanged
	}
	return data.OperatorSession{}, false
}

func (server *Server) handleDeleteOperatorSession(w http.ResponseWriter, r *http.Request, sessionID string) {
	if !server.validateCSRF(w, r) {
		return
	}
	operator, tokenHash, err := server.currentOperator(r)
	if err != nil {
		writeAuthError(w, err)
		return
	}
	if err := server.repository.DeleteOperatorSessionByID(r.Context(), operator.ID, sessionID, tokenHash); err != nil {
		if code, ok := data.DomainErrorCode(err); ok && code == data.ErrorCodeAuthCurrentSessionRevokeForbidden {
			if auditErr := server.recordAuditEvent(r, operator, "auth.session_revoke", "operator_session", sessionID, "failure", map[string]string{
				"reason": "current_session_revoke_forbidden",
			}); auditErr != nil {
				writeError(w, http.StatusInternalServerError, auditErr.Error())
				return
			}
		}
		writeStoreError(w, err)
		return
	}
	if err := server.recordAuditEvent(r, operator, "auth.session_revoke", "operator_session", sessionID, "success", nil); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (server *Server) handleCurrentOperator(w http.ResponseWriter, r *http.Request) {
	operator, _, err := server.currentOperator(r)
	if err != nil {
		writeAuthError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, operator)
}

func (server *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if !server.validateCSRF(w, r) {
		return
	}
	operator, tokenHash, err := server.currentOperator(r)
	if err == nil {
		if err := server.repository.DeleteOperatorSession(r.Context(), tokenHash); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if err := server.recordAuditEvent(r, operator, "auth.logout", "operator", operator.ID, "success", nil); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	server.clearSessionCookie(w)
	server.clearCSRFCookie(w)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (server *Server) authenticateRequest(w http.ResponseWriter, r *http.Request) (data.Operator, bool) {
	operator, _, err := server.currentOperator(r)
	if err != nil {
		writeAuthError(w, err)
		return data.Operator{}, false
	}
	return operator, true
}

func (server *Server) currentOperator(r *http.Request) (data.Operator, string, error) {
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil || cookie.Value == "" {
		return data.Operator{}, "", data.ErrUnauthorized
	}
	tokenHash := sessionTokenHash(cookie.Value)
	operator, err := server.repository.GetOperatorBySession(r.Context(), tokenHash, time.Now().UTC())
	if err != nil {
		return data.Operator{}, "", err
	}
	return operator, tokenHash, nil
}

func (server *Server) setSessionCookie(w http.ResponseWriter, token string, expiresAt time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		Expires:  expiresAt,
		MaxAge:   int(server.sessionTTL.Seconds()),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   server.cookieSecure,
	})
}

func (server *Server) setCSRFCookie(w http.ResponseWriter, token string, expiresAt time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     csrfCookieName,
		Value:    token,
		Path:     "/",
		Expires:  expiresAt,
		MaxAge:   int(server.sessionTTL.Seconds()),
		HttpOnly: false,
		SameSite: http.SameSiteLaxMode,
		Secure:   server.cookieSecure,
	})
}

func (server *Server) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   server.cookieSecure,
	})
}

func (server *Server) clearCSRFCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     csrfCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: false,
		SameSite: http.SameSiteLaxMode,
		Secure:   server.cookieSecure,
	})
}

func newSessionToken() (string, string, error) {
	var bytes [32]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return "", "", fmt.Errorf("generate session token: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(bytes[:])
	return token, sessionTokenHash(token), nil
}

func sessionTokenHash(token string) string {
	digest := sha256.Sum256([]byte(token))
	return hex.EncodeToString(digest[:])
}
