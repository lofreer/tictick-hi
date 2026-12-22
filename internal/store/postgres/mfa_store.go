// Per-operator locking serializes enrollment, factor use and session issuance.
package postgres

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"image/png"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/lofreer/tictick-hi/internal/data"
	"github.com/pquerna/otp/totp"
)

func (store *Store) GetMFAStatus(ctx context.Context, id, token string) (data.MFAStatus, error) {
	var status data.MFAStatus
	err := store.pool.QueryRow(ctx, `SELECT cardinality(recovery_hashes), COALESCE(recovery_session=$2 AND recovery_until>now(),false)
		FROM operator_mfa WHERE operator_id=$1 AND last_step IS NOT NULL`, id, token).Scan(&status.RecoveryRemaining, &status.RecentRecovery)
	if err == pgx.ErrNoRows {
		return status, nil
	}
	status.Enabled = err == nil
	return status, err
}

func (store *Store) withMFASession(ctx context.Context, id, token string, change func(pgx.Tx) error) error {
	tx, err := store.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = lockSessionOwner(ctx, tx, id); err != nil {
		return err
	}
	var current string
	err = tx.QueryRow(ctx, `SELECT token_hash FROM operator_sessions WHERE operator_id=$1 AND token_hash=$2
		AND expires_at>clock_timestamp() AND last_active_at>$3 FOR UPDATE`, id, token, time.Now().Add(-data.SessionIdleLimit)).Scan(&current)
	if err == pgx.ErrNoRows {
		return data.ErrUnauthorized
	}
	if err != nil {
		return err
	}
	if err = change(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func recoveryHash(code string) string {
	normalized := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(code), "-", ""))
	digest := sha256.Sum256([]byte(normalized))
	return hex.EncodeToString(digest[:])
}

func (store *Store) BeginMFA(ctx context.Context, op data.Operator, token string) (data.MFASetup, error) {
	var setup data.MFASetup
	key, err := totp.Generate(totp.GenerateOpts{Issuer: "Tictick-Hi", AccountName: op.Username, SecretSize: 20})
	if err != nil {
		return setup, err
	}
	encrypted, err := store.secretBox.Seal(key.Secret())
	if err != nil {
		return setup, err
	}
	img, err := key.Image(300, 300)
	if err != nil {
		return setup, err
	}
	var buf bytes.Buffer
	if err = png.Encode(&buf, img); err != nil {
		return setup, err
	}
	setup.QRCode = "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
	setup.Secret = key.Secret()
	hashes := make([]string, 8)
	for i := range hashes {
		var raw [16]byte
		if _, err = rand.Read(raw[:]); err != nil {
			return data.MFASetup{}, err
		}
		s := hex.EncodeToString(raw[:])
		code := strings.Join([]string{s[:8], s[8:16], s[16:24], s[24:]}, "-")
		hashes[i] = recoveryHash(code)
		setup.RecoveryCodes = append(setup.RecoveryCodes, code)
	}
	err = store.withMFASession(ctx, op.ID, token, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `INSERT INTO operator_mfa(operator_id,secret_ciphertext,recovery_hashes,pending_session,pending_until)
			VALUES ($1,$2,$3,$4,clock_timestamp()+interval '10 minutes')
			ON CONFLICT(operator_id) DO UPDATE SET secret_ciphertext=EXCLUDED.secret_ciphertext,
			  recovery_hashes=EXCLUDED.recovery_hashes,pending_session=EXCLUDED.pending_session,pending_until=EXCLUDED.pending_until
			WHERE operator_mfa.last_step IS NULL`, op.ID, encrypted, hashes, token)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return data.ErrMFAState
		}
		return nil
	})
	if err != nil {
		return data.MFASetup{}, err
	}
	return setup, nil
}

// Accept a single adjacent time step for clock drift, never a used or older step.
func (store *Store) checkTOTP(ciphertext, code string, last int64, now time.Time) (int64, error) {
	if len(code) != 6 {
		return 0, data.ErrMFAInvalid
	}
	secret, err := store.secretBox.Open(ciphertext)
	if err != nil {
		return 0, err
	}
	matched := int64(-1)
	for step := now.Unix()/30 - 1; step <= now.Unix()/30+1; step++ {
		expected, err := totp.GenerateCode(secret, time.Unix(step*30, 0))
		if err != nil {
			return 0, err
		}
		if subtle.ConstantTimeCompare([]byte(expected), []byte(code)) == 1 && step > last {
			matched = step
		}
	}
	if matched < 0 {
		return 0, data.ErrMFAInvalid
	}
	return matched, nil
}

func (store *Store) EnableMFA(ctx context.Context, id, token, code string) error {
	return store.withMFASession(ctx, id, token, func(tx pgx.Tx) error {
		var encrypted string
		err := tx.QueryRow(ctx, `SELECT secret_ciphertext FROM operator_mfa
			WHERE operator_id=$1 AND pending_session=$2 AND pending_until>clock_timestamp() FOR UPDATE`, id, token).Scan(&encrypted)
		if err == pgx.ErrNoRows {
			return data.ErrMFAState
		}
		if err != nil {
			return err
		}
		step, err := store.checkTOTP(encrypted, code, -1, time.Now())
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `UPDATE operator_mfa SET last_step=$2,pending_session=NULL,pending_until=NULL WHERE operator_id=$1`, id, step); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `DELETE FROM operator_sessions WHERE operator_id=$1 AND token_hash<>$2`, id, token)
		return err
	})
}

type activeFactor struct {
	encrypted      string
	last           int64
	recovery       []string
	recentRecovery bool
}

func readFactor(ctx context.Context, tx pgx.Tx, id, token string) (activeFactor, error) {
	var f activeFactor
	err := tx.QueryRow(ctx, `SELECT secret_ciphertext,last_step,recovery_hashes,COALESCE(recovery_session=$2 AND recovery_until>clock_timestamp(),false)
		FROM operator_mfa WHERE operator_id=$1 AND last_step IS NOT NULL FOR UPDATE`, id, token).Scan(&f.encrypted, &f.last, &f.recovery, &f.recentRecovery)
	return f, err
}

func (f activeFactor) recoveryIndex(code string) int {
	hash := recoveryHash(code)
	for i, item := range f.recovery {
		if subtle.ConstantTimeCompare([]byte(item), []byte(hash)) == 1 {
			return i
		}
	}
	return -1
}

func (store *Store) verifyLoginFactor(ctx context.Context, tx pgx.Tx, s data.OperatorSession, now time.Time) error {
	f, err := readFactor(ctx, tx, s.OperatorID, s.TokenHash)
	if err == pgx.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	code := strings.TrimSpace(s.VerificationCode)
	if code == "" {
		return data.ErrMFARequired
	}
	if i := f.recoveryIndex(code); i >= 0 {
		_, err = tx.Exec(ctx, `UPDATE operator_mfa SET recovery_hashes=array_remove(recovery_hashes,$2),
			 recovery_session=$3,recovery_until=$4 WHERE operator_id=$1`, s.OperatorID, f.recovery[i], s.TokenHash, now.Add(5*time.Minute))
		return err
	}
	step, err := store.checkTOTP(f.encrypted, code, f.last, now)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE operator_mfa SET last_step=$2 WHERE operator_id=$1`, s.OperatorID, step)
	return err
}

func (store *Store) DisableMFA(ctx context.Context, id, token, code string) error {
	return store.withMFASession(ctx, id, token, func(tx pgx.Tx) error {
		f, err := readFactor(ctx, tx, id, token)
		if err == pgx.ErrNoRows {
			return data.ErrMFAState
		}
		if err != nil {
			return err
		}
		// A just-redeemed final recovery code also permits replacing a lost phone.
		if !(f.recentRecovery && code == "") && f.recoveryIndex(code) < 0 {
			if _, err = store.checkTOTP(f.encrypted, code, f.last, time.Now()); err != nil {
				return err
			}
		}
		if _, err = tx.Exec(ctx, `DELETE FROM operator_mfa WHERE operator_id=$1`, id); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `DELETE FROM operator_sessions WHERE operator_id=$1 AND token_hash<>$2`, id, token)
		return err
	})
}
