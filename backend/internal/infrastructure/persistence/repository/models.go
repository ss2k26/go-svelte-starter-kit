package repository

import (
	"time"

	"fondasi/internal/domain"
)

// The row types carry the column mapping, so the domain entities stay free of database concerns.
// Timestamps are written and returned as UTC (drivers may hand them back in the local zone).

func utcPtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

type userRow struct {
	ID              string     `db:"id" repo:"pk"`
	Email           string     `db:"email" repo:"immutable"`
	Username        string     `db:"username"`
	Name            string     `db:"name"`
	PasswordHash    string     `db:"password_hash"`
	EmailVerifiedAt *time.Time `db:"email_verified_at"`
	TOTPSecret      string     `db:"totp_secret"`
	TOTPEnabled     bool       `db:"totp_enabled"`
	TOTPLastStep    int64      `db:"totp_last_step"`
	CreatedAt       time.Time  `db:"created_at" repo:"immutable"`
	UpdatedAt       time.Time  `db:"updated_at"`
}

func newUserRow(u *domain.User) *userRow {
	return &userRow{u.ID, u.Email, u.Username, u.Name, u.PasswordHash, utcPtr(u.EmailVerifiedAt), u.TOTPSecret,
		u.TOTPEnabled, u.TOTPLastStep, u.CreatedAt.UTC(), u.UpdatedAt.UTC()}
}

func (r *userRow) entity() *domain.User {
	return &domain.User{ID: r.ID, Email: r.Email, Username: r.Username, Name: r.Name, PasswordHash: r.PasswordHash,
		EmailVerifiedAt: utcPtr(r.EmailVerifiedAt), TOTPSecret: r.TOTPSecret, TOTPEnabled: r.TOTPEnabled,
		TOTPLastStep: r.TOTPLastStep, CreatedAt: r.CreatedAt.UTC(), UpdatedAt: r.UpdatedAt.UTC()}
}

type sessionRow struct {
	ID         string    `db:"id" repo:"pk"`
	UserID     string    `db:"user_id" repo:"immutable"`
	TokenHash  string    `db:"token_hash"`
	CSRFToken  string    `db:"csrf_token"`
	UserAgent  string    `db:"user_agent"`
	IP         string    `db:"ip"`
	CreatedAt  time.Time `db:"created_at" repo:"immutable"`
	LastSeenAt time.Time `db:"last_seen_at"`
	ExpiresAt  time.Time `db:"expires_at"`
}

func newSessionRow(s *domain.Session) *sessionRow {
	return &sessionRow{s.ID, s.UserID, s.TokenHash, s.CSRFToken, s.UserAgent, s.IP,
		s.CreatedAt.UTC(), s.LastSeenAt.UTC(), s.ExpiresAt.UTC()}
}

func (r *sessionRow) entity() *domain.Session {
	return &domain.Session{ID: r.ID, UserID: r.UserID, TokenHash: r.TokenHash, CSRFToken: r.CSRFToken,
		UserAgent: r.UserAgent, IP: r.IP, CreatedAt: r.CreatedAt.UTC(), LastSeenAt: r.LastSeenAt.UTC(), ExpiresAt: r.ExpiresAt.UTC()}
}

type tokenRow struct {
	ID        string     `db:"id" repo:"pk"`
	UserID    string     `db:"user_id" repo:"immutable"`
	Purpose   string     `db:"purpose" repo:"immutable"`
	TokenHash string     `db:"token_hash" repo:"immutable"`
	ExpiresAt time.Time  `db:"expires_at"`
	UsedAt    *time.Time `db:"used_at"`
	CreatedAt time.Time  `db:"created_at" repo:"immutable"`
}

func newTokenRow(t *domain.OneTimeToken) *tokenRow {
	return &tokenRow{t.ID, t.UserID, string(t.Purpose), t.TokenHash, t.ExpiresAt.UTC(), utcPtr(t.UsedAt), t.CreatedAt.UTC()}
}

func (r *tokenRow) entity() *domain.OneTimeToken {
	return &domain.OneTimeToken{ID: r.ID, UserID: r.UserID, Purpose: domain.TokenPurpose(r.Purpose), TokenHash: r.TokenHash,
		ExpiresAt: r.ExpiresAt.UTC(), UsedAt: utcPtr(r.UsedAt), CreatedAt: r.CreatedAt.UTC()}
}

type recoveryRow struct {
	ID       string     `db:"id" repo:"pk"`
	UserID   string     `db:"user_id" repo:"immutable"`
	CodeHash string     `db:"code_hash" repo:"immutable"`
	UsedAt   *time.Time `db:"used_at"`
}

type auditRow struct {
	ID        string    `db:"id" repo:"pk"`
	UserID    *string   `db:"user_id"` // NULL for unknown users
	Action    string    `db:"action"`
	IP        string    `db:"ip"`
	UserAgent string    `db:"user_agent"`
	Detail    string    `db:"detail"`
	CreatedAt time.Time `db:"created_at" repo:"immutable"`
}
