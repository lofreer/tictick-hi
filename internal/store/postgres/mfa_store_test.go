// Use a real database to exercise session locking and recovery-code consumption.
package postgres

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/lofreer/tictick-hi/internal/data"
	"github.com/pquerna/otp/totp"
)

func TestIntegrationAuthenticator(t *testing.T) {
	t.Setenv("ENCRYPTION_KEY", strings.Repeat("ab", 32))
	store := openIntegrationStore(t)
	ctx, cancel := testContext(t)
	defer cancel()
	op, err := store.CreateOperator(ctx, data.CreateOperator{Username: integrationID("mfa"), Password: "testpass123A", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	defer store.pool.Exec(ctx, "DELETE FROM operators WHERE id=$1", op.ID)
	newSession := func(code string) data.OperatorSession {
		return data.OperatorSession{ID: integrationID("sess"), TokenHash: integrationID("token"), OperatorID: op.ID, ExpiresAt: time.Now().Add(time.Hour), VerificationCode: code}
	}
	initial := newSession("")
	if err = store.CreateOperatorSession(ctx, initial); err != nil {
		t.Fatal(err)
	}
	setup, err := store.BeginMFA(ctx, op, initial.TokenHash)
	if err != nil || !strings.HasPrefix(setup.QRCode, "data:image/png;base64,") || len(setup.RecoveryCodes) != 8 {
		t.Fatal("setup", err)
	}
	var stored string
	if err = store.pool.QueryRow(ctx, "SELECT row_to_json(m)::text FROM operator_mfa m WHERE operator_id=$1", op.ID).Scan(&stored); err != nil || strings.Contains(stored, setup.Secret) || strings.Contains(stored, setup.RecoveryCodes[0]) {
		t.Fatal("secret storage", err)
	}
	other := newSession("")
	if err = store.CreateOperatorSession(ctx, other); err != nil {
		t.Fatal("pending setup changed sign-in", err)
	}
	if err = store.EnableMFA(ctx, op.ID, initial.TokenHash, "bad"); !errors.Is(err, data.ErrMFAInvalid) {
		t.Fatal(err)
	}
	code, err := totp.GenerateCode(setup.Secret, time.Now().Add(-30*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if err = store.EnableMFA(ctx, op.ID, other.TokenHash, code); !errors.Is(err, data.ErrMFAState) {
		t.Fatal("cross-session setup", err)
	}
	if _, err = store.pool.Exec(ctx, "UPDATE operator_mfa SET pending_until=now() WHERE operator_id=$1", op.ID); err != nil {
		t.Fatal(err)
	}
	if err = store.EnableMFA(ctx, op.ID, initial.TokenHash, code); !errors.Is(err, data.ErrMFAState) {
		t.Fatal("expired setup", err)
	}
	setup, err = store.BeginMFA(ctx, op, initial.TokenHash)
	if err != nil {
		t.Fatal(err)
	}
	code, err = totp.GenerateCode(setup.Secret, time.Now().Add(-30*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if err = store.EnableMFA(ctx, op.ID, initial.TokenHash, code); err != nil {
		t.Fatal(err)
	}
	if _, err = store.GetOperatorBySession(ctx, other.TokenHash, time.Now()); !errors.Is(err, data.ErrUnauthorized) {
		t.Fatal("old session not revoked", err)
	}
	if _, err = store.BeginMFA(ctx, op, initial.TokenHash); !errors.Is(err, data.ErrMFAState) {
		t.Fatal("replaced enabled factor", err)
	}
	if err = store.CreateOperatorSession(ctx, newSession("")); !errors.Is(err, data.ErrMFARequired) {
		t.Fatal("password accepted alone", err)
	}
	if err = store.CreateOperatorSession(ctx, newSession(code)); !errors.Is(err, data.ErrMFAInvalid) {
		t.Fatal("replayed code", err)
	}
	fresh, err := totp.GenerateCode(setup.Secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{fresh, setup.RecoveryCodes[0]} {
		results := make(chan error, 4)
		for range 4 {
			sess := newSession(value)
			go func() { results <- store.CreateOperatorSession(ctx, sess) }()
		}
		success := 0
		for range 4 {
			err = <-results
			if err == nil {
				success++
			} else if !errors.Is(err, data.ErrMFAInvalid) {
				t.Fatal(err)
			}
		}
		if success != 1 {
			t.Fatalf("concurrent redemptions: %d", success)
		}
	}
	status, err := store.GetMFAStatus(ctx, op.ID, initial.TokenHash)
	if err != nil || !status.Enabled || status.RecoveryRemaining != 7 || status.RecentRecovery {
		t.Fatal(status, err)
	}
	if err = store.DisableMFA(ctx, op.ID, initial.TokenHash, ""); !errors.Is(err, data.ErrMFAInvalid) {
		t.Fatal(err)
	}
	recovered := newSession(setup.RecoveryCodes[1])
	if err = store.CreateOperatorSession(ctx, recovered); err != nil {
		t.Fatal(err)
	}
	if err = store.DisableMFA(ctx, op.ID, recovered.TokenHash, ""); err != nil {
		t.Fatal(err)
	}
	if err = store.CreateOperatorSession(ctx, newSession("")); err != nil {
		t.Fatal(err)
	}
}
