package repository

import (
	"fondasi/internal/infrastructure/persistence/database"
	"fondasi/internal/usecase"
)

// Compile-time proof that the repositories satisfy the ports.
var (
	_ usecase.UserRepository         = (*UserRepo)(nil)
	_ usecase.SessionRepository      = (*SessionRepo)(nil)
	_ usecase.TokenRepository        = (*TokenRepo)(nil)
	_ usecase.RecoveryCodeRepository = (*RecoveryRepo)(nil)
	_ usecase.AuditRepository        = (*AuditRepo)(nil)
)

// Store groups the repositories of the application. Register new repositories here.
type Store struct {
	Users    *UserRepo
	Sessions *SessionRepo
	Tokens   *TokenRepo
	Recovery *RecoveryRepo
	Audit    *AuditRepo
}

func NewStore(db *database.DB) *Store {
	return &Store{Users: NewUserRepo(db), Sessions: NewSessionRepo(db), Tokens: NewTokenRepo(db),
		Recovery: NewRecoveryRepo(db), Audit: NewAuditRepo(db)}
}
