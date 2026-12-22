// Exercise the authenticated routes without a real account or trading worker.
package api

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/lofreer/tictick-hi/internal/data"
)

func TestSessionPolicy(t *testing.T) {
	repo := newFakeRepository()
	server := NewServerWithConfig(repo, Config{SessionTTL: 24 * time.Hour})
	first := loginTestOperator(t, server)
	if first.session.MaxAge != 8*3600 {
		t.Fatalf("cookie max age %d", first.session.MaxAge)
	}
	second := loginTestOperator(t, server)
	third := loginTestOperator(t, server)
	fourth := loginTestOperator(t, server)
	if len(repo.sessions) != 3 || serveAuthenticated(server, first, http.MethodGet, "/api/auth/me", "").Code != 401 {
		t.Fatal("concurrent cap not enforced")
	}
	for _, test := range []struct{ method, path string }{{"POST", "/api/auth/activity"}, {"DELETE", "/api/auth/sessions"}} {
		if r := serveAuthenticatedWithoutCSRF(server, second, test.method, test.path, ""); r.Code != 403 {
			t.Fatalf("%s missing CSRF: %d", test.path, r.Code)
		}
	}
	hash := sessionTokenHash(second.session.Value)
	s := repo.sessions[hash]
	s.LastActiveAt = time.Now().UTC().Add(-29 * time.Minute)
	repo.sessions[hash] = s
	if r := serveAuthenticated(server, second, http.MethodGet, "/api/auth/me", ""); r.Code != 200 || !repo.sessions[hash].LastActiveAt.Equal(s.LastActiveAt) {
		t.Fatal("passive request renewed session")
	}
	if r := serveAuthenticated(server, second, http.MethodPost, "/api/auth/activity", ""); r.Code != 200 || !repo.sessions[hash].LastActiveAt.After(s.LastActiveAt) {
		t.Fatal("user interaction failed to renew")
	}
	if r := serveAuthenticated(server, second, http.MethodDelete, "/api/auth/sessions", ""); r.Code != 200 || !strings.Contains(r.Body.String(), `"revokedSessionCount":2`) {
		t.Fatalf("revoke others: %d %s", r.Code, r.Body)
	}
	for _, old := range []*authTestSession{third, fourth} {
		if r := serveAuthenticated(server, old, http.MethodGet, "/api/auth/me", ""); r.Code != 401 {
			t.Fatal("old session still accepted")
		}
	}
	if r := serveAuthenticated(server, second, http.MethodGet, "/api/auth/me", ""); r.Code != 200 {
		t.Fatal("current session signed out")
	}
	assertAuditAction(t, repo.auditEvents, "auth.sessions_revoke_others", "operator", s.OperatorID)
	if !data.SessionDeadline(s.ExpiresAt, s.ExpiresAt.Add(-time.Minute)).Equal(s.ExpiresAt) {
		t.Fatal("absolute deadline extended")
	}
}

func TestSameBrowserReplacesLogin(t *testing.T) {
	repo, server, cookie := newAuthenticatedTestServer(t)
	login := serveAuthenticated(server, cookie, "POST", "/api/auth/login", `{"username":"`+testUsername+`","password":"`+testPassword+`"}`)
	if login.Code != 200 || len(repo.sessions) != 1 || serveAuthenticated(server, cookie, "GET", "/api/auth/me", "").Code != 401 {
		t.Fatal("re-login should rotate the browser session")
	}
}
