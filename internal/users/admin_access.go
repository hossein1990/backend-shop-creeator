package users

import (
	"crypto/sha256"
	"database/sql"
	"errors"
	"log"
	"net/http"
	"strings"
)

func (r *Repository) RequireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		if r.checkAdmin(w, req) {
			next(w, req)
		}
	}
}

func (r *Repository) checkAdmin(w http.ResponseWriter, req *http.Request) bool {
	w.Header().Set("Cache-Control", "no-store")
	parts := strings.Fields(req.Header.Get("Authorization"))
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || len(parts[1]) != 43 {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return false
	}

	digest := sha256.Sum256([]byte(parts[1]))
	const query = `
		SELECT 1
		FROM user_sessions AS session
		JOIN users AS account ON account.id = session.user_id
		WHERE session.token_hash = $1 AND session.expires_at > now()
		  AND account.active AND account.user_type = 1`
	var allowed int
	err := r.db.QueryRowContext(req.Context(), query, digest[:]).Scan(&allowed)
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return false
	}
	if err != nil {
		log.Printf("admin access check failed: %v", err)
		http.Error(w, "Service Unavailable", http.StatusServiceUnavailable)
		return false
	}
	return true
}
