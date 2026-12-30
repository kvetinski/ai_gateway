package rag

import (
	"aigateway/internal/privacy"
	"aigateway/internal/telemetry"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

type Index struct {
	DB *sql.DB
	AI privacy.Client
}
type Hit struct {
	ID      string  `json:"id"`
	Heading string  `json:"heading"`
	Excerpt string  `json:"excerpt"`
	Score   float64 `json:"score"`
}

var slug = regexp.MustCompile("^[a-z][a-z0-9-]{0,63}$")

func sections(text string) []Hit {
	heading := "Overview"
	var lines []string
	var out []Hit
	flush := func() {
		if body := strings.TrimSpace(strings.Join(lines, "\n")); body != "" {
			out = append(out, Hit{Heading: heading, Excerpt: body})
		}
		lines = nil
	}
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "#") && strings.HasPrefix(strings.TrimLeft(line, "#"), " ") {
			flush()
			heading = strings.TrimSpace(strings.TrimLeft(line, "#"))
			continue
		}
		lines = append(lines, line)
	}
	flush()
	return out
}
func vector(v []float32) string { b, _ := json.Marshal(v); return string(b) }
func (idx Index) Put(ctx context.Context, id, doc string) error {
	if !slug.MatchString(id) {
		return errors.New("expected public runbook slug")
	}
	safe, err := idx.AI.Redact(ctx, []string{doc})
	if err != nil {
		return err
	}
	hash := fmt.Sprintf("%x", sha256.Sum256([]byte("minilm-v1:"+safe[0])))
	var existing string
	err = idx.DB.QueryRowContext(ctx, "SELECT digest FROM documents WHERE id=$1", id).Scan(&existing)
	if err == nil && existing == hash {
		return nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	parts := sections(safe[0])
	if len(parts) == 0 {
		return errors.New("empty runbook")
	}
	texts := make([]string, len(parts))
	for i, h := range parts {
		texts[i] = h.Excerpt
	}
	chunks, err := idx.AI.Chunk(ctx, texts)
	if err != nil {
		return err
	}
	var entries []Hit
	var inputs []string
	for i, group := range chunks {
		for _, body := range group {
			entries = append(entries, Hit{Heading: parts[i].Heading, Excerpt: body})
			inputs = append(inputs, parts[i].Heading+"\n"+body)
		}
	}
	vectors, err := idx.AI.Embed(ctx, inputs)
	if err != nil {
		return err
	}
	tx, err := idx.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, `INSERT INTO documents(id,digest) VALUES($1,$2)
 ON CONFLICT(id) DO UPDATE SET digest=excluded.digest,indexed_at=now()`, id, hash)
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM document_chunks WHERE document_id=$1", id); err != nil {
		return err
	}
	for i, h := range entries {
		if _, err = tx.ExecContext(ctx, "INSERT INTO document_chunks VALUES($1,$2,$3,$4,$5::vector)", id, i, h.Heading, h.Excerpt, vector(vectors[i])); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Search takes a redacted question. Clients must redact before invoking it.
func (idx Index) Search(ctx context.Context, safe string, k int) ([]Hit, error) {
	if k < 1 || k > 10 || strings.TrimSpace(safe) == "" {
		return nil, errors.New("invalid search")
	}
	ctx, span := telemetry.Tracer.Start(ctx, "rag.retrieve")
	defer span.End()
	defer telemetry.Observe("retrieve", time.Now())
	vectors, err := idx.AI.Embed(ctx, []string{safe})
	if err != nil {
		return nil, err
	}
	rows, err := idx.DB.QueryContext(ctx, `SELECT document_id,heading,excerpt,1-(embedding <=> $1::vector)
 FROM document_chunks ORDER BY embedding <=> $1::vector,document_id,ordinal LIMIT $2`, vector(vectors[0]), k)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	hits := []Hit{}
	for rows.Next() {
		var h Hit
		if err := rows.Scan(&h.ID, &h.Heading, &h.Excerpt, &h.Score); err != nil {
			return nil, err
		}
		hits = append(hits, h)
	}
	return hits, rows.Err()
}
