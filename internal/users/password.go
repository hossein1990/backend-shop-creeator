package users

import (
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

func (r *Repository) ChangePassword(w http.ResponseWriter, req *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	fail := func(status int, code string) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": code})
	}
	internal := func(err error) {
		log.Printf("change password: %v", err)
		fail(http.StatusInternalServerError, "internal_error")
	}

	parts := strings.Fields(req.Header.Get("Authorization"))
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || len(parts[1]) != 43 {
		fail(http.StatusUnauthorized, "invalid_session")
		return
	}
	digest := sha256.Sum256([]byte(parts[1]))
	const lookup = `
		SELECT account.id
		FROM user_sessions AS session
		JOIN users AS account ON account.id = session.user_id
		WHERE session.token_hash = $1 AND session.expires_at > now() AND account.active`
	var id string
	err := r.db.QueryRowContext(req.Context(), lookup, digest[:]).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		fail(http.StatusUnauthorized, "invalid_session")
		return
	}
	if err != nil {
		internal(err)
		return
	}

	var input struct {
		New string `json:"new_password"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, req.Body, 4096))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil || decoder.Decode(new(any)) != io.EOF {
		fail(http.StatusBadRequest, "invalid_body")
		return
	}
	if utf8.RuneCountInString(input.New) < 8 || len(input.New) > 72 {
		fail(http.StatusBadRequest, "invalid_new_password")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(input.New), bcrypt.DefaultCost)
	if err != nil {
		internal(err)
		return
	}

	const update = `
		UPDATE users SET password_hash = $2
		WHERE id = $1 AND active AND EXISTS (
		    SELECT 1 FROM user_sessions WHERE token_hash = $3
		      AND user_id = $1 AND expires_at > now()
		)
		RETURNING id`
	err = r.db.QueryRowContext(req.Context(), update, id, string(hash), digest[:]).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		fail(http.StatusConflict, "account_changed")
		return
	}
	if err != nil {
		internal(err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
