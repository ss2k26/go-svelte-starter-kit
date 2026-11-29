-- +goose Up
-- fondasi schema (SQLite 3.35+). Same tables as the MySQL schema; timestamps are DATETIME columns (stored as UTC text),
-- ids and hashes are compared byte for byte (the default BINARY collation), foreign keys cascade.

CREATE TABLE users (
  id                CHAR(32)     NOT NULL PRIMARY KEY,
  email             VARCHAR(254) NOT NULL,
  username          VARCHAR(30)  NOT NULL,
  name              VARCHAR(80)  NOT NULL,
  password_hash     VARCHAR(255) NOT NULL,
  email_verified_at DATETIME     NULL,
  totp_secret       VARCHAR(64)  NOT NULL DEFAULT '',
  totp_enabled      INTEGER      NOT NULL DEFAULT 0,
  totp_last_step    INTEGER      NOT NULL DEFAULT 0,
  created_at        DATETIME     NOT NULL,
  updated_at        DATETIME     NOT NULL
);

CREATE UNIQUE INDEX uq_users_email ON users (email);

CREATE UNIQUE INDEX uq_users_username ON users (username);

CREATE TABLE sessions (
  id           CHAR(32)     NOT NULL PRIMARY KEY,
  user_id      CHAR(32)     NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  token_hash   CHAR(64)     NOT NULL,
  csrf_token   VARCHAR(64)  NOT NULL,
  user_agent   VARCHAR(255) NOT NULL DEFAULT '',
  ip           VARCHAR(45)  NOT NULL DEFAULT '',
  created_at   DATETIME     NOT NULL,
  last_seen_at DATETIME     NOT NULL,
  expires_at   DATETIME     NOT NULL
);

CREATE UNIQUE INDEX uq_sessions_token ON sessions (token_hash);

CREATE INDEX idx_sessions_user ON sessions (user_id);

CREATE INDEX idx_sessions_expires ON sessions (expires_at);

CREATE TABLE one_time_tokens (
  id         CHAR(32)    NOT NULL PRIMARY KEY,
  user_id    CHAR(32)    NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  purpose    VARCHAR(32) NOT NULL,
  token_hash CHAR(64)    NOT NULL,
  expires_at DATETIME    NOT NULL,
  used_at    DATETIME    NULL,
  created_at DATETIME    NOT NULL
);

CREATE UNIQUE INDEX uq_tokens_hash ON one_time_tokens (token_hash);

CREATE INDEX idx_tokens_user ON one_time_tokens (user_id, purpose);

CREATE INDEX idx_tokens_expires ON one_time_tokens (expires_at);

CREATE TABLE recovery_codes (
  id        CHAR(32) NOT NULL PRIMARY KEY,
  user_id   CHAR(32) NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  code_hash CHAR(64) NOT NULL,
  used_at   DATETIME NULL
);

CREATE INDEX idx_recovery_lookup ON recovery_codes (user_id, code_hash);

CREATE TABLE audit_events (
  id         CHAR(32)     NOT NULL PRIMARY KEY,
  user_id    CHAR(32)     NULL,
  action     VARCHAR(40)  NOT NULL,
  ip         VARCHAR(45)  NOT NULL DEFAULT '',
  user_agent VARCHAR(255) NOT NULL DEFAULT '',
  detail     VARCHAR(255) NOT NULL DEFAULT '',
  created_at DATETIME     NOT NULL
);

CREATE INDEX idx_audit_user ON audit_events (user_id, created_at);

CREATE INDEX idx_audit_created ON audit_events (created_at);

-- +goose Down
DROP TABLE audit_events;
DROP TABLE recovery_codes;
DROP TABLE one_time_tokens;
DROP TABLE sessions;
DROP TABLE users;
