package platform

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
)

const (
	testIssuer = "https://example.supabase.co/auth/v1"
	testSecret = "local test key, never used in production"
)

func TestIdentityAndHealth(t *testing.T) {
	ctx := t.Context()
	container, err := postgres.Run(ctx, "postgres:17-alpine", postgres.BasicWaitStrategies())
	if container != nil {
		t.Cleanup(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			if err := container.Terminate(ctx); err != nil {
				t.Error(err)
			}
		})
	}
	if err != nil {
		t.Fatal(err)
	}
	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	a, b := uuid.New(), uuid.New()
	if _, err := admin.Exec(ctx, `
		CREATE SCHEMA auth;
		CREATE TABLE auth.users (id uuid PRIMARY KEY, secret text NOT NULL);
		ALTER TABLE auth.users ENABLE ROW LEVEL SECURITY;
		CREATE ROLE orderly_api LOGIN BYPASSRLS PASSWORD 'local-test-password';
		GRANT USAGE ON SCHEMA auth TO orderly_api;
		GRANT SELECT (id) ON auth.users TO orderly_api;
	`); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, `INSERT INTO auth.users VALUES ($1, 'private-a'), ($2, 'private-b')`, a, b); err != nil {
		t.Fatal(err)
	}
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.User = "orderly_api"
	config.ConnConfig.Password = "local-test-password"
	db, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	mux := routes(db, slog.New(slog.NewTextHandler(io.Discard, nil)), testIssuer, testSecret)
	expires := time.Now().Add(time.Hour)
	signed := func(id uuid.UUID) string {
		return bearer(t, id.String(), testIssuer, "authenticated", "authenticated", expires, jwt.SigningMethodHS256, testSecret)
	}
	for _, tc := range []struct{ id, other uuid.UUID }{{a, b}, {b, a}} {
		res := request(mux, "/api/me?user_id="+tc.other.String(), signed(tc.id))
		var got map[string]string
		if res.Code != http.StatusOK || res.Header().Get("Cache-Control") != "no-store" || json.Unmarshal(res.Body.Bytes(), &got) != nil || len(got) != 1 || got["id"] != tc.id.String() {
			t.Fatalf("expected only caller %s, got %d %s", tc.id, res.Code, res.Body)
		}
	}
	if res := request(mux, "/api/me", signed(uuid.New())); res.Code != http.StatusUnauthorized || res.Body.Len() != 0 {
		t.Fatalf("missing user must not disclose either row: %d %s", res.Code, res.Body)
	}
	if res := request(mux, "/readyz", ""); res.Code != http.StatusOK {
		t.Fatalf("ready with database: %d", res.Code)
	}
	if res := request(mux, "/metrics", ""); res.Code != http.StatusOK {
		t.Fatalf("metrics unavailable: %d", res.Code)
	}
	db.Close()
	for path, expected := range map[string]int{"/healthz": 200, "/readyz": 503, "/api/me": 503} {
		if res := request(mux, path, signed(a)); res.Code != expected {
			t.Errorf("%s without database: got %d, want %d", path, res.Code, expected)
		}
	}
}

func TestRejectInvalidCredentialsBeforeQuery(t *testing.T) {
	mux := routes(nil, slog.Default(), testIssuer, testSecret)
	id := uuid.NewString()
	expires := time.Now().Add(time.Hour)
	for _, tc := range []struct {
		name, auth string
	}{
		{"absent", ""},
		{"malformed", "Bearer garbage"},
		{"bad signature", bearer(t, id, testIssuer, "authenticated", "authenticated", expires, jwt.SigningMethodHS256, "wrong key")},
		{"wrong algorithm", bearer(t, id, testIssuer, "authenticated", "authenticated", expires, jwt.SigningMethodHS384, testSecret)},
		{"wrong issuer", bearer(t, id, "https://other.example/auth/v1", "authenticated", "authenticated", expires, jwt.SigningMethodHS256, testSecret)},
		{"wrong audience", bearer(t, id, testIssuer, "anon", "authenticated", expires, jwt.SigningMethodHS256, testSecret)},
		{"wrong role", bearer(t, id, testIssuer, "authenticated", "anon", expires, jwt.SigningMethodHS256, testSecret)},
		{"invalid subject", bearer(t, "not-a-uuid", testIssuer, "authenticated", "authenticated", expires, jwt.SigningMethodHS256, testSecret)},
		{"expired", bearer(t, id, testIssuer, "authenticated", "authenticated", time.Now().Add(-time.Hour), jwt.SigningMethodHS256, testSecret)},
		{"no expiration", bearer(t, id, testIssuer, "authenticated", "authenticated", time.Time{}, jwt.SigningMethodHS256, testSecret)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := request(mux, "/api/me", tc.auth)
			if res.Code != http.StatusUnauthorized || res.Header().Get("WWW-Authenticate") != "Bearer" || res.Body.Len() != 0 {
				t.Fatalf("expected unauthenticated response, got %d %s", res.Code, res.Body)
			}
		})
	}
}

func bearer(t *testing.T, subject, issuer, audience, role string, expires time.Time, alg jwt.SigningMethod, secret string) string {
	t.Helper()
	claims := jwt.MapClaims{"sub": subject, "iss": issuer, "aud": audience, "role": role}
	if !expires.IsZero() {
		claims["exp"] = expires.Unix()
	}
	token, err := jwt.NewWithClaims(alg, claims).SignedString([]byte(secret))
	if err != nil {
		t.Fatal(err)
	}
	return "Bearer " + token
}

func request(handler http.Handler, path, auth string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	return res
}
