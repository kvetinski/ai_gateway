package auth

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"golang.org/x/time/rate"
	"strings"
)

type Key struct {
	ID    int64
	limit *rate.Limiter
}
type Keys map[[32]byte]Key
type keyID struct{}

func ID(ctx context.Context) int64 { id, _ := ctx.Value(keyID{}).(int64); return id }
func New(ctx context.Context, db *sql.DB, keys string, rpm int) (Keys, error) {
	out := Keys{}
	for i, v := range strings.Split(keys, ",") {
		raw := strings.TrimSpace(v)
		if raw == "" || rpm <= 0 {
			return nil, errors.New("GATEWAY_KEYS and a positive rpm are required")
		}
		digest := sha256.Sum256([]byte(raw))
		id := int64(i + 1)
		limit := rpm
		if db != nil {
			err := db.QueryRowContext(ctx, `INSERT INTO api_keys(digest,rpm) VALUES($1,$2)
    ON CONFLICT(digest) DO UPDATE SET digest=excluded.digest RETURNING id,rpm`, digest[:], rpm).Scan(&id, &limit)
			if err != nil {
				return nil, err
			}
		}
		out[digest] = Key{id, rate.NewLimiter(rate.Limit(limit)/60, limit)}
	}
	return out, nil
}
func (keys Keys) Check(ctx context.Context, header string) (context.Context, int) {
	token, ok := strings.CutPrefix(header, "Bearer ")
	k, known := keys[sha256.Sum256([]byte(token))]
	if !ok || !known {
		return ctx, 401
	}
	if !k.limit.Allow() {
		return ctx, 429
	}
	return context.WithValue(ctx, keyID{}, k.ID), 200
}
