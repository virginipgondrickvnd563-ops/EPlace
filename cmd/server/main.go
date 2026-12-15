package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"eplace/internal/database"
	"eplace/internal/demo"
	"eplace/internal/httpapi"
	"eplace/internal/storage"
	"github.com/jackc/pgx/v5/pgxpool"
)

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("server stopped", "error", err)
		os.Exit(1)
	}
}
func run(log *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	secret := os.Getenv("JWT_SECRET")
	if len(secret) < 32 {
		return &configError{"JWT_SECRET must contain at least 32 bytes"}
	}
	start, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	pool, err := pgxpool.New(start, env("DATABASE_URL", "postgres://eplace:eplace@localhost:5432/eplace?sslmode=disable"))
	if err != nil {
		return err
	}
	defer pool.Close()
	if err = pool.Ping(start); err != nil {
		return err
	}
	if err = database.Migrate(start, pool); err != nil {
		return err
	}
	store, err := storage.New(start, env("MINIO_ENDPOINT", "localhost:9000"), env("MINIO_ACCESS_KEY", "eplace"), env("MINIO_SECRET_KEY", "eplace-local-password"), env("MINIO_BUCKET", "eplace"), env("MINIO_SECURE", "false") == "true")
	if err != nil {
		return err
	}
	if env("DEMO_SEED", "false") == "true" {
		if err = demo.Seed(start, pool, store); err != nil {
			return err
		}
	}
	srv := &http.Server{Addr: env("HTTP_ADDR", ":8080"), Handler: httpapi.New(pool, store, secret, log).Handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 25 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
	done := make(chan error, 1)
	go func() { log.Info("listening", "address", srv.Addr); done <- srv.ListenAndServe() }()
	select {
	case err = <-done:
		if err == http.ErrServerClosed {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(shutdown)
	}
}

type configError struct{ message string }

func (e *configError) Error() string { return e.message }
