package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/lofreer/tictick-hi/internal/data"
)

func (store *Store) ListOperatorSessions(
	ctx context.Context,
	operatorID string,
	currentTokenHash string,
	now time.Time,
) ([]data.OperatorSession, error) {
	if _, err := store.pool.Exec(ctx, `
		DELETE FROM operator_sessions
		 WHERE expires_at <= $1 OR last_active_at <= $2`, now, now.Add(-data.SessionIdleLimit)); err != nil {
		return nil, fmt.Errorf("delete expired operator sessions: %w", err)
	}

	rows, err := store.pool.Query(ctx, `
		SELECT id, operator_id, token_hash, coalesce(remote_addr, ''), coalesce(user_agent, ''),
		       expires_at, created_at, last_active_at, token_hash = $2 AS current
		  FROM operator_sessions
		 WHERE operator_id = $1
		   AND expires_at > $3 AND last_active_at > $4
		 ORDER BY current DESC, created_at DESC`,
		operatorID,
		currentTokenHash,
		now, now.Add(-data.SessionIdleLimit),
	)
	if err != nil {
		return nil, fmt.Errorf("list operator sessions: %w", err)
	}
	defer rows.Close()

	sessions, err := pgx.CollectRows(rows, scanOperatorSession)
	if err != nil {
		return nil, fmt.Errorf("collect operator sessions: %w", err)
	}
	return sessions, nil
}

func (store *Store) DeleteOperatorSessionByID(
	ctx context.Context,
	operatorID string,
	sessionID string,
	currentTokenHash string,
) error {
	var tokenHash string
	err := store.pool.QueryRow(ctx, `
		SELECT token_hash
		  FROM operator_sessions
		 WHERE id = $1
		   AND operator_id = $2`,
		sessionID,
		operatorID,
	).Scan(&tokenHash)
	if err == pgx.ErrNoRows {
		return data.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("get operator session: %w", err)
	}
	if tokenHash == currentTokenHash {
		return data.AuthCurrentSessionRevokeForbiddenError()
	}

	tag, err := store.pool.Exec(ctx, `
		DELETE FROM operator_sessions
		 WHERE id = $1
		   AND operator_id = $2`,
		sessionID,
		operatorID,
	)
	if err != nil {
		return fmt.Errorf("delete operator session by id: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return data.ErrNotFound
	}
	return nil
}

func scanOperatorSession(row pgx.CollectableRow) (data.OperatorSession, error) {
	var session data.OperatorSession
	err := row.Scan(
		&session.ID,
		&session.OperatorID,
		&session.TokenHash,
		&session.RemoteAddr,
		&session.UserAgent,
		&session.ExpiresAt,
		&session.CreatedAt,
		&session.LastActiveAt,
		&session.Current,
	)
	session.ExpiresAt = data.SessionDeadline(session.ExpiresAt, session.LastActiveAt)
	return session, err
}

// Serialize logins and "sign out others" per operator. The old cookie identifies a
// browser session without guessing from shared IP addresses or user agents.
func (store *Store) CreateOperatorSession(ctx context.Context, session data.OperatorSession) error {
	tx, err := store.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = lockSessionOwner(ctx, tx, session.OperatorID); err != nil {
		return err
	}
	now := time.Now().UTC()
	if err = store.verifyLoginFactor(ctx, tx, session, now); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `
		DELETE FROM operator_sessions
		 WHERE operator_id = $1
		   AND (expires_at <= $2 OR last_active_at <= $3 OR token_hash = $4)`,
		session.OperatorID, now, now.Add(-data.SessionIdleLimit), session.PreviousTokenHash); err != nil {
		return fmt.Errorf("remove obsolete operator sessions: %w", err)
	}
	if _, err = tx.Exec(ctx, `
		DELETE FROM operator_sessions WHERE id IN (
		  SELECT id FROM operator_sessions WHERE operator_id = $1
		   ORDER BY last_active_at DESC, created_at DESC, id DESC OFFSET $2
		)`, session.OperatorID, data.MaxOperatorSessions-1); err != nil {
		return fmt.Errorf("limit operator sessions: %w", err)
	}
	if _, err = tx.Exec(ctx, `
		INSERT INTO operator_sessions (id, token_hash, operator_id, expires_at, remote_addr, user_agent, created_at, last_active_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $7)`,
		session.ID, session.TokenHash, session.OperatorID, session.ExpiresAt, session.RemoteAddr, session.UserAgent, now); err != nil {
		return fmt.Errorf("create operator session: %w", err)
	}
	return tx.Commit(ctx)
}

func lockSessionOwner(ctx context.Context, tx pgx.Tx, id string) error {
	var locked string
	err := tx.QueryRow(ctx, "SELECT id FROM operators WHERE id=$1 AND enabled FOR UPDATE", id).Scan(&locked)
	if err == pgx.ErrNoRows {
		return data.ErrUnauthorized
	}
	return err
}

func (store *Store) TouchOperatorSession(ctx context.Context, tokenHash string, now time.Time) (time.Time, error) {
	var absolute, active time.Time
	err := store.pool.QueryRow(ctx, `
		UPDATE operator_sessions s SET last_active_at = greatest(last_active_at, $2)
		  FROM operators o
		 WHERE s.token_hash = $1 AND s.expires_at > $2 AND s.last_active_at > $3
		   AND o.id = s.operator_id AND o.enabled
		 RETURNING s.expires_at, s.last_active_at`, tokenHash, now, now.Add(-data.SessionIdleLimit)).Scan(&absolute, &active)
	if err == pgx.ErrNoRows {
		return time.Time{}, data.ErrUnauthorized
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("update operator activity: %w", err)
	}
	return data.SessionDeadline(absolute, active), nil
}

func (store *Store) DeleteOtherOperatorSessions(ctx context.Context, operatorID, currentTokenHash string, now time.Time) (int, error) {
	tx, err := store.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	if err = lockSessionOwner(ctx, tx, operatorID); err != nil {
		return 0, err
	}
	var id string
	err = tx.QueryRow(ctx, `
		SELECT id FROM operator_sessions
		 WHERE operator_id = $1 AND token_hash = $2 AND expires_at > $3 AND last_active_at > $4
		 FOR UPDATE`,
		operatorID, currentTokenHash, now, now.Add(-data.SessionIdleLimit)).Scan(&id)
	if err == pgx.ErrNoRows {
		return 0, data.ErrUnauthorized
	}
	if err != nil {
		return 0, err
	}
	tag, err := tx.Exec(ctx, `
		DELETE FROM operator_sessions WHERE operator_id = $1 AND id <> $2
		   AND expires_at > $3 AND last_active_at > $4`, operatorID, id, now, now.Add(-data.SessionIdleLimit))
	if err != nil {
		return 0, fmt.Errorf("revoke other sessions: %w", err)
	}
	return int(tag.RowsAffected()), tx.Commit(ctx)
}
