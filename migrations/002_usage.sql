-- +goose Up
CREATE TABLE requests (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 key_id bigint NOT NULL REFERENCES api_keys(id),
 created_at timestamptz NOT NULL DEFAULT now(),
 alias text NOT NULL, status integer NOT NULL, latency_ms bigint NOT NULL
);
CREATE INDEX requests_key ON requests(key_id,created_at);
CREATE TABLE provider_attempts (
 request_id bigint NOT NULL REFERENCES requests(id),
 ordinal integer NOT NULL, provider text NOT NULL, model text NOT NULL,
 kind text NOT NULL, status integer NOT NULL, latency_ms bigint NOT NULL,
 incomplete boolean NOT NULL, input_tokens bigint, output_tokens bigint,
 price_version text, estimated_usd numeric(20,10),
 PRIMARY KEY(request_id,ordinal)
);
-- +goose Down
DROP TABLE provider_attempts, requests;
