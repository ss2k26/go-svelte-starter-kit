-- +goose Up
-- username is already part of 00001 on this engine. This file keeps the version numbers equal on every engine.
SELECT 1;

-- +goose Down
SELECT 1;
