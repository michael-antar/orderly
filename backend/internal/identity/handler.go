package identity

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/michael-antar/orderly/backend/internal/api"
)

type Handler struct {
	db     *pgxpool.Pool
	logger *slog.Logger
	parser *jwt.Parser
	secret []byte
}

func NewHandler(db *pgxpool.Pool, logger *slog.Logger, issuer, secret string) *Handler {
	return &Handler{db: db, logger: logger, secret: []byte(secret), parser: jwt.NewParser(
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(issuer), jwt.WithAudience("authenticated"), jwt.WithExpirationRequired(),
	)}
}

type sessionClaims struct {
	jwt.RegisteredClaims
	Role string `json:"role"`
}

func (h *Handler) subject(authorization string) (uuid.UUID, bool) {
	scheme, bearer, ok := strings.Cut(authorization, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return uuid.Nil, false
	}
	var claims sessionClaims
	if _, err := h.parser.ParseWithClaims(bearer, &claims, func(*jwt.Token) (any, error) {
		return h.secret, nil
	}); err != nil || claims.Role != "authenticated" {
		return uuid.Nil, false
	}
	id, err := uuid.Parse(claims.Subject)
	return id, err == nil && id != uuid.Nil
}

func (h *Handler) GetMe(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	subject, ok := h.subject(r.Header.Get("Authorization"))
	if !ok {
		unauthorized(w)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	var id uuid.UUID
	err := h.db.QueryRow(ctx, `SELECT id FROM auth.users WHERE id = $1`, subject).Scan(&id)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		unauthorized(w)
	case err != nil:
		h.logger.WarnContext(r.Context(), "identity lookup unavailable")
		w.WriteHeader(http.StatusServiceUnavailable)
	default:
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(api.Identity{Id: id}); err != nil {
			h.logger.DebugContext(r.Context(), "identity response interrupted")
		}
	}
}

func unauthorized(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", "Bearer")
	w.WriteHeader(http.StatusUnauthorized)
}
