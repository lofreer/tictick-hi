package postgres

import (
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/lofreer/tictick-hi/internal/data"
)

func TestOperatorSessionStorePersistsClientContext(t *testing.T) {
	store := openIntegrationStore(t)
	ctx, cancel := testContext(t)
	defer cancel()

	operator, err := store.CreateOperator(ctx, data.CreateOperator{
		Username: integrationID("session_context"),
		Password: "secret123A",
		Enabled:  true,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := testContext(t)
		defer cleanupCancel()
		_, _ = store.pool.Exec(cleanupCtx, `DELETE FROM operators WHERE id = $1`, operator.ID)
	})

	now := time.Date(2026, 7, 7, 8, 0, 0, 0, time.UTC)
	session := data.OperatorSession{
		ID:         integrationID("os"),
		OperatorID: operator.ID,
		TokenHash:  integrationID("token"),
		RemoteAddr: "203.0.113.24",
		UserAgent:  "tictick-hi-test/1.0",
		ExpiresAt:  now.Add(time.Hour),
	}
	if err := store.CreateOperatorSession(ctx, session); err != nil {
		t.Fatal(err)
	}

	sessions, err := store.ListOperatorSessions(ctx, operator.ID, session.TokenHash, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 1 {
		t.Fatalf("sessions = %#v", sessions)
	}
	if sessions[0].RemoteAddr != session.RemoteAddr || sessions[0].UserAgent != session.UserAgent {
		t.Fatalf("unexpected session context: %#v", sessions[0])
	}
}

func TestOperatorSessionStoreRejectsRevokingCurrentSession(t *testing.T) {
	store := openIntegrationStore(t)
	ctx, cancel := testContext(t)
	defer cancel()

	operator, err := store.CreateOperator(ctx, data.CreateOperator{
		Username: integrationID("session_current"),
		Password: "secret123A",
		Enabled:  true,
	})
	if err != nil {
		t.Fatal(err)
	}
	session := data.OperatorSession{
		ID:         integrationID("os_current"),
		OperatorID: operator.ID,
		TokenHash:  integrationID("token_current"),
		ExpiresAt:  time.Now().UTC().Add(time.Hour),
	}
	if err := store.CreateOperatorSession(ctx, session); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := testContext(t)
		defer cleanupCancel()
		_, _ = store.pool.Exec(cleanupCtx, `DELETE FROM operators WHERE id = $1`, operator.ID)
	})

	err = store.DeleteOperatorSessionByID(ctx, operator.ID, session.ID, session.TokenHash)
	if !errors.Is(err, data.ErrInvalidState) {
		t.Fatalf("DeleteOperatorSessionByID error = %v, want invalid state", err)
	}
	if code, ok := data.DomainErrorCode(err); !ok || code != data.ErrorCodeAuthCurrentSessionRevokeForbidden {
		t.Fatalf("DeleteOperatorSessionByID code = %q, %t; want %q, true", code, ok, data.ErrorCodeAuthCurrentSessionRevokeForbidden)
	}
}

func TestSessionDeadlineAndConcurrentLimit(t *testing.T) {
	store := openIntegrationStore(t)
	ctx, cancel := testContext(t)
	defer cancel()
	user, err := store.CreateOperator(ctx, data.CreateOperator{Username: integrationID("session_policy"), Password: "secret123A", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	defer store.pool.Exec(ctx, "DELETE FROM operators WHERE id=$1", user.ID)
	seq := 0
	newSession := func() data.OperatorSession {
		seq++
		key := user.ID + "-" + strconv.Itoa(seq)
		return data.OperatorSession{ID: "os-" + key, OperatorID: user.ID, TokenHash: "test-" + key, ExpiresAt: time.Now().UTC().Add(data.SessionAbsoluteLimit)}
	}
	results := make(chan error, 6)
	for range 6 {
		s := newSession()
		go func() { results <- store.CreateOperatorSession(ctx, s) }()
	}
	for range 6 {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now().UTC()
	sessions, err := store.ListOperatorSessions(ctx, user.ID, "", now)
	if err != nil || len(sessions) != 3 {
		t.Fatalf("concurrent sessions=%d err=%v", len(sessions), err)
	}
	// Interact with the oldest browser, so the middle one is now least recently used.
	deadline, err := store.TouchOperatorSession(ctx, sessions[2].TokenHash, now.Add(time.Minute))
	if err != nil || deadline.Sub(now.Truncate(time.Microsecond)) != 31*time.Minute {
		t.Fatalf("activity deadline %v %v", deadline, err)
	}
	newest := newSession()
	if err = store.CreateOperatorSession(ctx, newest); err != nil {
		t.Fatal(err)
	}
	if _, err = store.GetOperatorBySession(ctx, sessions[1].TokenHash, now); !errors.Is(err, data.ErrUnauthorized) {
		t.Fatalf("least recent session retained: %v", err)
	}
	replacement := newSession()
	replacement.PreviousTokenHash = newest.TokenHash
	if err = store.CreateOperatorSession(ctx, replacement); err != nil {
		t.Fatal(err)
	}
	if _, err = store.GetOperatorBySession(ctx, newest.TokenHash, now); !errors.Is(err, data.ErrUnauthorized) {
		t.Fatal("old browser login still valid")
	}
	count, err := store.DeleteOtherOperatorSessions(ctx, user.ID, replacement.TokenHash, now)
	if err != nil || count != 2 {
		t.Fatalf("revoked %d others: %v", count, err)
	}
	signedIn, err := store.GetOperatorBySession(ctx, replacement.TokenHash, now.Add(29*time.Minute))
	if err != nil || signedIn.SessionExpiresAt == nil {
		t.Fatalf("current login lost: %v", err)
	}
	expired := *signedIn.SessionExpiresAt
	if _, err = store.GetOperatorBySession(ctx, replacement.TokenHash, expired); !errors.Is(err, data.ErrUnauthorized) {
		t.Fatal("read extended idle deadline")
	}
	if _, err = store.TouchOperatorSession(ctx, replacement.TokenHash, expired); !errors.Is(err, data.ErrUnauthorized) {
		t.Fatal("resurrected expired session")
	}
	sessions, err = store.ListOperatorSessions(ctx, user.ID, "", expired)
	if err != nil || len(sessions) != 0 {
		t.Fatalf("idle sessions=%d err=%v", len(sessions), err)
	}
}
