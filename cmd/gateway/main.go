package main

import (
	"aigateway/internal/api"
	"aigateway/internal/auth"
	"aigateway/internal/config"
	"aigateway/internal/storage"
	"aigateway/internal/telemetry"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error("gateway stopped", "error", err)
		os.Exit(1)
	}
}
func run() error {
	c, err := config.Load()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	shutdown, err := telemetry.Init(ctx)
	if err != nil {
		return err
	}
	defer shutdown()
	initCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	db, err := storage.Open(initCtx, os.Getenv("DATABASE_URL"))
	for err != nil && initCtx.Err() == nil {
		slog.Warn("waiting for database")
		select {
		case <-initCtx.Done():
			return initCtx.Err()
		case <-time.After(2 * time.Second):
		}
		db, err = storage.Open(initCtx, os.Getenv("DATABASE_URL"))
	}
	if err != nil {
		return err
	}
	defer db.Close()
	keys, err := auth.New(initCtx, db, os.Getenv("GATEWAY_KEYS"), c.RPM)
	if err != nil {
		return err
	}
	srv := &http.Server{Addr: c.Listen, Handler: api.New(c, db, keys), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, IdleTimeout: 90 * time.Second, WriteTimeout: c.Deadline + 5*time.Second}
	done := make(chan error, 1)
	go func() { slog.Info("listening", "address", c.Listen); done <- srv.ListenAndServe() }()
	select {
	case err := <-done:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		drain, cancel := context.WithTimeout(context.Background(), c.Deadline+time.Second)
		defer cancel()
		return srv.Shutdown(drain)
	}
	return nil
}
