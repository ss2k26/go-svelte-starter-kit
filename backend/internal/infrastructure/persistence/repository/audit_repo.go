package repository

import (
	"context"

	"fondasi/internal/domain"
	"fondasi/internal/infrastructure/persistence/database"
)

// AuditRepo implements usecase.AuditRepository (append only).
type AuditRepo struct{ crud *BaseRepo[auditRow] }

func NewAuditRepo(db *database.DB) *AuditRepo {
	return &AuditRepo{MustBaseRepo[auditRow](db, "audit_events")}
}

func (r *AuditRepo) Add(ctx context.Context, e *domain.AuditEvent) error {
	var uid *string
	if e.UserID != "" {
		uid = &e.UserID
	}
	return r.crud.Create(ctx, &auditRow{ID: e.ID, UserID: uid, Action: e.Action, IP: e.IP, UserAgent: e.UserAgent,
		Detail: e.Detail, CreatedAt: e.CreatedAt.UTC()})
}
