-- +goose Up
CREATE EXTENSION IF NOT EXISTS vector;
CREATE TABLE documents (
 id text PRIMARY KEY, digest text NOT NULL, indexed_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE document_chunks (
 document_id text NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
 ordinal integer NOT NULL, heading text NOT NULL, excerpt text NOT NULL,
 embedding vector(384) NOT NULL,
 PRIMARY KEY(document_id,ordinal)
);
-- +goose Down
DROP TABLE document_chunks, documents;
