-- +goose Up
-- fondasi schema (PostgreSQL 13+). Same tables as the other engines; timestamps are TIMESTAMPTZ, comparisons are exact
-- (usernames and emails are lower-cased by the application), foreign keys cascade. VARCHAR, not CHAR: no space padding.

CREATE TABLE users (
  id                VARCHAR(32)     NOT NULL PRIMARY KEY,
  email             VARCHAR(254) NOT NULL,
  username          VARCHAR(30)  NOT NULL,
  name              VARCHAR(80)  NOT NULL,
  password_hash     VARCHAR(255) NOT NULL,
  email_verified_at TIMESTAMPTZ     NULL,
  totp_secret       VARCHAR(64)  NOT NULL DEFAULT '',
  totp_enabled      BOOLEAN      NOT NULL DEFAULT FALSE,
  totp_last_step    BIGINT       NOT NULL DEFAULT 0,
  created_at        TIMESTAMPTZ     NOT NULL,
  updated_at        TIMESTAMPTZ     NOT NULL
);

CREATE UNIQUE INDEX uq_users_email ON users (email);

CREATE UNIQUE INDEX uq_users_username ON users (username);

CREATE TABLE sessions (
  id           VARCHAR(32)     NOT NULL PRIMARY KEY,
  user_id      VARCHAR(32)     NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  token_hash   VARCHAR(64)     NOT NULL,
  csrf_token   VARCHAR(64)  NOT NULL,
  user_agent   VARCHAR(255) NOT NULL DEFAULT '',
  ip           VARCHAR(45)  NOT NULL DEFAULT '',
  created_at   TIMESTAMPTZ     NOT NULL,
  last_seen_at TIMESTAMPTZ     NOT NULL,
  expires_at   TIMESTAMPTZ     NOT NULL
);

CREATE UNIQUE INDEX uq_sessions_token ON sessions (token_hash);

CREATE INDEX idx_sessions_user ON sessions (user_id);

CREATE INDEX idx_sessions_expires ON sessions (expires_at);

CREATE TABLE one_time_tokens (
  id         VARCHAR(32)    NOT NULL PRIMARY KEY,
  user_id    VARCHAR(32)    NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  purpose    VARCHAR(32) NOT NULL,
  token_hash VARCHAR(64)    NOT NULL,
  expires_at TIMESTAMPTZ    NOT NULL,
  used_at    TIMESTAMPTZ    NULL,
  created_at TIMESTAMPTZ    NOT NULL
);

CREATE UNIQUE INDEX uq_tokens_hash ON one_time_tokens (token_hash);

CREATE INDEX idx_tokens_user ON one_time_tokens (user_id, purpose);

CREATE INDEX idx_tokens_expires ON one_time_tokens (expires_at);

CREATE TABLE recovery_codes (
  id        VARCHAR(32) NOT NULL PRIMARY KEY,
  user_id   VARCHAR(32) NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  code_hash VARCHAR(64) NOT NULL,
  used_at   TIMESTAMPTZ NULL
);

CREATE INDEX idx_recovery_lookup ON recovery_codes (user_id, code_hash);

CREATE TABLE audit_events (
  id         VARCHAR(32)     NOT NULL PRIMARY KEY,
  user_id    VARCHAR(32)     NULL,
  action     VARCHAR(40)  NOT NULL,
  ip         VARCHAR(45)  NOT NULL DEFAULT '',
  user_agent VARCHAR(255) NOT NULL DEFAULT '',
  detail     VARCHAR(255) NOT NULL DEFAULT '',
  created_at TIMESTAMPTZ     NOT NULL
);

CREATE INDEX idx_audit_user ON audit_events (user_id, created_at);

CREATE INDEX idx_audit_created ON audit_events (created_at);

-- +goose Down
DROP TABLE audit_events;
DROP TABLE recovery_codes;
DROP TABLE one_time_tokens;
DROP TABLE sessions;
DROP TABLE users;
