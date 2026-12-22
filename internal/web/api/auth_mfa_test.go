// HTTP tests use a deterministic factor. Real rotating codes are tested with PostgreSQL.
package api

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/lofreer/tictick-hi/internal/data"
)

func (repo *fakeRepository) GetMFAStatus(context.Context, string, string) (data.MFAStatus, error) {
	return data.MFAStatus{Enabled: repo.mfaEnabled}, nil
}

func (repo *fakeRepository) BeginMFA(context.Context, data.Operator, string) (data.MFASetup, error) {
	if repo.mfaEnabled {
		return data.MFASetup{}, data.ErrMFAState
	}
	return data.MFASetup{Secret: "TEST-ONLY"}, nil
}

func (repo *fakeRepository) EnableMFA(_ context.Context, _, _, code string) error {
	if code != "123456" {
		return data.ErrMFAInvalid
	}
	repo.mfaEnabled = true
	return nil
}

func (repo *fakeRepository) DisableMFA(_ context.Context, _, _, code string) error {
	if code != "123456" {
		return data.ErrMFAInvalid
	}
	repo.mfaEnabled = false
	return nil
}

func TestMFAEnrollmentAndLogin(t *testing.T) {
	repo, server, cookie := newAuthenticatedTestServer(t)
	creds := `{"currentPassword":"` + testPassword + `"}`
	for _, action := range []string{"setup", "confirm", "disable"} {
		if r := serveAuthenticatedWithoutCSRF(server, cookie, "POST", "/api/auth/mfa/"+action, creds); r.Code != 403 {
			t.Fatal("missing CSRF accepted", action, r.Code)
		}
	}
	if r := serveAuthenticated(server, cookie, "POST", "/api/auth/mfa/setup", `{"currentPassword":"wrong"}`); r.Code != 403 {
		t.Fatal(r.Code)
	}
	if r := serveAuthenticated(server, cookie, "POST", "/api/auth/mfa/setup", creds); r.Code != 200 || r.Header().Get("Cache-Control") != "no-store" || repo.mfaEnabled {
		t.Fatal("setup", r.Code)
	}
	if r := serveAuthenticated(server, cookie, "POST", "/api/auth/mfa/confirm", `{"code":"123456"}`); r.Code != 200 || !repo.mfaEnabled {
		t.Fatal("confirm", r.Code)
	}
	for _, check := range []struct {
		code   string
		status int
		reason string
	}{{"", 401, "mfa_required"}, {"000000", 401, "mfa_invalid"}, {"123456", 200, ""}} {
		login := `{"username":"` + testUsername + `","password":"` + testPassword + `","verificationCode":"` + check.code + `"}`
		r := serveAuthenticated(server, cookie, http.MethodPost, "/api/auth/login", login)
		if r.Code != check.status || !strings.Contains(r.Body.String(), check.reason) {
			t.Fatal("unexpected response", r.Code)
		}
		if check.status == 401 && (len(r.Result().Cookies()) != 0 || len(repo.sessions) != 1) {
			t.Fatal("session created before valid MFA")
		}
	}
}

func TestMFAChallengesDoNotResetRateLimit(t *testing.T) {
	repo, server, cookie := newAuthenticatedTestServer(t)
	repo.mfaEnabled = true
	creds := `{"username":"` + testUsername + `","password":"` + testPassword + `"`
	for range 5 {
		for _, extra := range []string{`}`, `,"verificationCode":"wrong"}`} {
			r := serveAuthenticated(server, cookie, "POST", "/api/auth/login", creds+extra)
			if r.Code != 401 || len(r.Result().Cookies()) > 0 {
				t.Fatal(r.Code)
			}
		}
	}
	if r := serveAuthenticated(server, cookie, "POST", "/api/auth/login", creds+`,"verificationCode":"123456"}`); r.Code != 429 {
		t.Fatal("not rate limited", r.Code)
	}
}

func TestMFADisableNeedsPasswordAndFactor(t *testing.T) {
	repo, server, cookie := newAuthenticatedTestServer(t)
	repo.mfaEnabled = true
	for _, input := range []string{`{"code":"123456"}`, `{"currentPassword":"` + testPassword + `"}`} {
		if r := serveAuthenticated(server, cookie, "POST", "/api/auth/mfa/disable", input); r.Code != 403 || !repo.mfaEnabled {
			t.Fatal("disabled", r.Code)
		}
	}
	if r := serveAuthenticated(server, cookie, "POST", "/api/auth/mfa/disable", `{"currentPassword":"`+testPassword+`","code":"123456"}`); r.Code != 200 || repo.mfaEnabled {
		t.Fatal("failed disable", r.Code)
	}
}
