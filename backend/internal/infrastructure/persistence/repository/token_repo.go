package repository

import (
	"context"
	"time"

	"fondasi/internal/domain"
	"fondasi/internal/infrastructure/persistence/database"
	"fondasi/internal/infrastructure/persistence/sqlbuild"
)

// TokenRepo implements usecase.TokenRepository (one-time e-mail tokens).
type TokenRepo struct {
	db   *database.DB
	crud *BaseRepo[tokenRow]
}

func NewTokenRepo(db *database.DB) *TokenRepo {
	return &TokenRepo{db, MustBaseRepo[tokenRow](db, "one_time_tokens")}
}

func (r *TokenRepo) Create(ctx context.Context, t *domain.OneTimeToken) error {
	return r.crud.Create(ctx, newTokenRow(t))
}

func (r *TokenRepo) ByHash(ctx context.Context, p domain.TokenPurpose, hash string) (*domain.OneTimeToken, error) {
	row, err := r.crud.FindOne(ctx, sqlbuild.Eq("purpose", string(p)), sqlbuild.Eq("token_hash", hash))
	if err != nil {
		return nil, err
	}
	return row.entity(), nil
}

// MarkUsed is atomic: of two concurrent requests with the same token exactly one gets true.
func (r *TokenRepo) MarkUsed(ctx context.Context, id string, at time.Time) (bool, error) {
	n, err := r.db.ExecAffected(ctx, `UPDATE one_time_tokens SET used_at = ? WHERE id = ? AND used_at IS NULL`, at.UTC(), id)
	return n >= 1, err
}

func (r *TokenRepo) DeleteByUser(ctx context.Context, userID string, p domain.TokenPurpose) error {
	_, err := r.crud.DeleteWhere(ctx, sqlbuild.Eq("user_id", userID), sqlbuild.Eq("purpose", string(p)))
	return err
}

func (r *TokenRepo) DeleteExpired(ctx context.Context, now time.Time) (int64, error) {
	return r.crud.DeleteWhere(ctx, sqlbuild.Lt("expires_at", now.UTC()))
}
