package platform

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/michael-antar/orderly/backend/internal/api"
	"github.com/michael-antar/orderly/backend/internal/identity"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

func Run(ctx context.Context, logger *slog.Logger) error {
	databaseURL := os.Getenv("DATABASE_URL")
	supabaseURL := strings.TrimRight(os.Getenv("SUPABASE_URL"), "/")
	secret := os.Getenv("SUPABASE_JWT_SECRET")
	if databaseURL == "" || supabaseURL == "" || secret == "" {
		return errors.New("DATABASE_URL, SUPABASE_URL and SUPABASE_JWT_SECRET are required")
	}
	project, err := url.Parse(supabaseURL)
	if err != nil || project.Scheme != "https" || project.Hostname() == "" || project.User != nil || project.Path != "" || project.RawQuery != "" || project.Fragment != "" {
		return errors.New("SUPABASE_URL must be an HTTPS project origin")
	}
	poolConfig, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return errors.New("invalid DATABASE_URL configuration")
	}
	poolConfig.MaxConns = 4
	poolConfig.ConnConfig.ConnectTimeout = 3 * time.Second
	db, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return errors.New("cannot initialize database pool")
	}
	defer db.Close()

	server := &http.Server{
		Addr:              ":8080",
		Handler:           routes(db, logger, supabaseURL+"/auth/v1", secret),
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	result := make(chan error, 1)
	go func() { result <- server.ListenAndServe() }()
	logger.Info("starting API", "addr", server.Addr)
	select {
	case err := <-result:
		return fmt.Errorf("listen: %w", err)
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			return errors.Join(err, server.Close())
		}
		if err := <-result; !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}

func routes(db *pgxpool.Pool, logger *slog.Logger, issuer, secret string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), time.Second)
		defer cancel()
		if err := db.Ping(ctx); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	mux.Handle("GET /metrics", promhttp.Handler())
	return api.HandlerFromMux(identity.NewHandler(db, logger, issuer, secret), mux)
}
