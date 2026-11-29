package repository

import (
	"context"
	"errors"
	"time"

	"fondasi/internal/domain"
	"fondasi/internal/infrastructure/persistence/database"
	"fondasi/internal/infrastructure/persistence/sqlbuild"
)

const maxListedSessions = 50

// SessionRepo implements usecase.SessionRepository: CRUD through BaseRepo plus its own SQL.
type SessionRepo struct {
	db   *database.DB
	crud *BaseRepo[sessionRow]
}

func NewSessionRepo(db *database.DB) *SessionRepo {
	return &SessionRepo{db, MustBaseRepo[sessionRow](db, "sessions")}
}

func (r *SessionRepo) Create(ctx context.Context, s *domain.Session) error {
	return r.crud.Create(ctx, newSessionRow(s))
}

func (r *SessionRepo) ByTokenHash(ctx context.Context, hash string) (*domain.Session, error) {
	row, err := r.crud.FindOne(ctx, sqlbuild.Eq("token_hash", hash))
	if err != nil {
		return nil, err
	}
	return row.entity(), nil
}

// Delete is idempotent: a session that is already gone is not an error.
func (r *SessionRepo) Delete(ctx context.Context, id string) error {
	if err := r.crud.Delete(ctx, id); !errors.Is(err, domain.ErrNotFound) {
		return err
	}
	return nil
}

func (r *SessionRepo) ListByUser(ctx context.Context, userID string) ([]*domain.Session, error) {
	rows, err := r.crud.List(ctx, sqlbuild.ListOptions{Where: []sqlbuild.Cond{sqlbuild.Eq("user_id", userID)},
		OrderBy: []sqlbuild.Order{sqlbuild.Desc("created_at")}, Limit: maxListedSessions})
	if err != nil {
		return nil, err
	}
	out := make([]*domain.Session, len(rows))
	for i, row := range rows {
		out[i] = row.entity()
	}
	return out, nil
}

// Touch records activity; a session revoked in the meantime is ignored.
func (r *SessionRepo) Touch(ctx context.Context, id string, seen time.Time) error {
	_, err := r.db.Exec(ctx, `UPDATE sessions SET last_seen_at = ? WHERE id = ?`, seen.UTC(), id)
	return err
}

func (r *SessionRepo) DeleteByUser(ctx context.Context, userID, exceptID string) error {
	_, err := r.db.Exec(ctx, `DELETE FROM sessions WHERE user_id = ? AND id <> ?`, userID, exceptID)
	return err
}

func (r *SessionRepo) DeleteExpired(ctx context.Context, now time.Time, idle time.Duration) (int64, error) {
	return r.db.ExecAffected(ctx, `DELETE FROM sessions WHERE expires_at < ? OR last_seen_at < ?`,
		now.UTC(), now.Add(-idle).UTC())
}
