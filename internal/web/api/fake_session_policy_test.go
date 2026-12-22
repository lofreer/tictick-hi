// Session-policy support for handler tests. PostgreSQL enforces these rules in production.
package api

import (
	"context"
	"time"

	"github.com/lofreer/tictick-hi/internal/data"
)

func (repo *fakeRepository) pruneTestSessions(newSession data.OperatorSession) {
	if old, ok := repo.sessions[newSession.PreviousTokenHash]; ok && old.OperatorID == newSession.OperatorID {
		delete(repo.sessions, newSession.PreviousTokenHash)
	}
	var oldest *data.OperatorSession
	count := 0
	for _, s := range repo.sessions {
		if s.OperatorID != newSession.OperatorID {
			continue
		}
		if !data.SessionDeadline(s.ExpiresAt, s.LastActiveAt).After(newSession.CreatedAt) {
			delete(repo.sessions, s.TokenHash)
			continue
		}
		count++
		if oldest == nil || s.LastActiveAt.Before(oldest.LastActiveAt) {
			oldest = &s
		}
	}
	if count >= data.MaxOperatorSessions {
		delete(repo.sessions, oldest.TokenHash)
	}
}

func (repo *fakeRepository) TouchOperatorSession(ctx context.Context, token string, now time.Time) (time.Time, error) {
	if _, err := repo.GetOperatorBySession(ctx, token, now); err != nil {
		return time.Time{}, err
	}
	s := repo.sessions[token]
	s.LastActiveAt = now
	repo.sessions[token] = s
	return data.SessionDeadline(s.ExpiresAt, s.LastActiveAt), nil
}

func (repo *fakeRepository) DeleteOtherOperatorSessions(ctx context.Context, id, token string, now time.Time) (int, error) {
	if user, err := repo.GetOperatorBySession(ctx, token, now); err != nil || user.ID != id {
		return 0, data.ErrUnauthorized
	}
	n := 0
	for k, s := range repo.sessions {
		if k != token && s.OperatorID == id {
			delete(repo.sessions, k)
			n++
		}
	}
	return n, nil
}
