package storage

import (
	"aigateway/migrations"
	"context"
	"database/sql"
	"errors"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func Open(ctx context.Context, url string) (*sql.DB, error) {
	if url == "" {
		return nil, errors.New("DATABASE_URL required")
	}
	db, err := sql.Open("pgx", url)
	if err != nil {
		return nil, errors.New("invalid database config")
	}
	db.SetMaxOpenConns(16)
	db.SetMaxIdleConns(8)
	if err = migrations.Up(ctx, db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}
