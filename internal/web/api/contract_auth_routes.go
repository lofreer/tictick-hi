// Authentication endpoints and session controls.
package api

import "net/http"

func addAuthContractPaths(paths map[string]apiPathItem) {
	addOperation(paths, "/api/auth/mfa", http.MethodGet, operation("auth", "getMFAStatus", "Read authenticator status", http.StatusOK, schemaRef("MFAStatus")))
	for _, action := range []string{"setup", "confirm", "disable"} {
		response := "StatusResponse"
		if action == "setup" {
			response = "MFASetup"
		}
		addOperation(paths, "/api/auth/mfa/"+action, http.MethodPost, operation("auth", action+"MFA", "Authenticator "+action, http.StatusOK, schemaRef(response), withCSRF(), withRequest(schemaRef("MFARequest")), withErrors(http.StatusBadRequest, http.StatusConflict, http.StatusTooManyRequests)))
	}
	addOperation(paths, "/api/auth/login", http.MethodPost, operation(
		"auth", "login", "Create an operator session", http.StatusOK, schemaRef("Operator"),
		withPublic(), withRequest(schemaRef("LoginRequest")), withErrors(http.StatusBadRequest, http.StatusUnauthorized, http.StatusTooManyRequests),
	))
	addOperation(paths, "/api/auth/me", http.MethodGet, operation(
		"auth", "currentOperator", "Read the current operator", http.StatusOK, schemaRef("Operator"),
	))
	addOperation(paths, "/api/auth/logout", http.MethodPost, operation(
		"auth", "logout", "Revoke the current operator session", http.StatusOK, schemaRef("StatusResponse"),
		withCSRF(),
	))
	addOperation(paths, "/api/auth/password", http.MethodPost, operation(
		"auth", "changeOperatorPassword", "Change the current operator password", http.StatusOK, schemaRef("ChangeOperatorPasswordResult"),
		withCSRF(), withRequest(schemaRef("ChangeOperatorPasswordRequest")), withErrors(http.StatusBadRequest, http.StatusUnauthorized),
	))
	addOperation(paths, "/api/auth/activity", http.MethodPost, operation(
		"auth", "recordSessionActivity", "Record an explicit user interaction", http.StatusOK, schemaRef("Operator"), withCSRF(),
	))
	addOperation(paths, "/api/auth/sessions", http.MethodDelete, operation(
		"auth", "revokeOtherSessions", "Sign out all other sessions for this operator", http.StatusOK, schemaRef("OperatorSessionRevokeResult"), withCSRF(),
	))
	addOperation(paths, "/api/auth/sessions", http.MethodGet, operation(
		"auth", "listOperatorSessions", "List current operator sessions", http.StatusOK, arraySchema(schemaRef("OperatorSession")),
	))
	addOperation(paths, "/api/auth/sessions/{id}", http.MethodDelete, operation(
		"auth", "revokeOperatorSession", "Revoke another operator session", http.StatusOK, schemaRef("StatusResponse"),
		withCSRF(), withParameters(pathParam("id", "Operator session id")), withErrors(http.StatusNotFound),
	))
}

// Paper commands keep their empty request body.
func withLiveConfirmation(config *operationConfig) {
	withRequest(schemaRef("LiveConfirmationRequest"))(config)
	config.requestBody.Required = false
}
