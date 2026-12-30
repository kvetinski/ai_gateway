-- +goose Up
CREATE TABLE api_keys (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    digest bytea NOT NULL UNIQUE,
    rpm integer NOT NULL CHECK (rpm > 0)
);
-- +goose Down
DROP TABLE api_keys;
