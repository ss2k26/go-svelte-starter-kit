package repository

import (
	"context"
	"time"

	"fondasi/internal/domain"
	"fondasi/internal/infrastructure/persistence/database"
	"fondasi/internal/infrastructure/persistence/sqlbuild"
)

// RecoveryRepo implements usecase.RecoveryCodeRepository.
type RecoveryRepo struct {
	db   *database.DB
	crud *BaseRepo[recoveryRow]
}

func NewRecoveryRepo(db *database.DB) *RecoveryRepo {
	return &RecoveryRepo{db, MustBaseRepo[recoveryRow](db, "recovery_codes")}
}

// Replace swaps all codes of a user in one transaction.
func (r *RecoveryRepo) Replace(ctx context.Context, userID string, codes []*domain.RecoveryCode) error {
	rows := make([]*recoveryRow, len(codes))
	for i, c := range codes {
		rows[i] = &recoveryRow{ID: c.ID, UserID: c.UserID, CodeHash: c.CodeHash} // new codes are unused
	}
	return r.db.InTx(ctx, func(ctx context.Context) error {
		if _, err := r.crud.DeleteWhere(ctx, sqlbuild.Eq("user_id", userID)); err != nil {
			return err
		}
		return r.crud.CreateMany(ctx, rows)
	})
}

// Consume marks the code used, atomically.
func (r *RecoveryRepo) Consume(ctx context.Context, userID, codeHash string, at time.Time) (bool, error) {
	n, err := r.db.ExecAffected(ctx, `UPDATE recovery_codes SET used_at = ? WHERE user_id = ? AND code_hash = ? AND used_at IS NULL`,
		at.UTC(), userID, codeHash)
	return n >= 1, err
}

func (r *RecoveryRepo) CountUnused(ctx context.Context, userID string) (int, error) {
	n, err := r.crud.Count(ctx, sqlbuild.Eq("user_id", userID), sqlbuild.IsNull("used_at"))
	return int(n), err
}
