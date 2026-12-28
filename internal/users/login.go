package users

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

func (r *Repository) Login(w http.ResponseWriter, req *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	respond := func(status int, body any) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(body)
	}
	fail := func(status int, code string) {
		respond(status, map[string]string{"error": code})
	}
	internalError := func(err error) {
		log.Printf("login failed: %v", err)
		fail(http.StatusInternalServerError, "internal_error")
	}

	var input struct {
		Mobile   string `json:"mobile"`
		Password string `json:"password"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, req.Body, 4096))
	if err := decoder.Decode(&input); err != nil || decoder.Decode(new(any)) != io.EOF {
		fail(http.StatusBadRequest, "invalid_body")
		return
	}
	input.Mobile = strings.TrimSpace(input.Mobile)
	if !mobilePattern.MatchString(input.Mobile) || len(input.Password) == 0 || len(input.Password) > 72 {
		fail(http.StatusBadRequest, "invalid_input")
		return
	}

	var id int64
	var fullName, email string
	var hash sql.NullString
	var active bool
	const lookup = `SELECT id, full_name, COALESCE(email, ''), password_hash, active FROM users WHERE mobile = $1`
	err := r.db.QueryRowContext(req.Context(), lookup, input.Mobile).Scan(&id, &fullName, &email, &hash, &active)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		internalError(err)
		return
	}
	// Run a password check for missing accounts as well.
	const dummyHash = "$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy"
	passwordHash := dummyHash
	if hash.Valid {
		passwordHash = hash.String
	}
	match := bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(input.Password)) == nil
	if !match || !hash.Valid || !active {
		fail(http.StatusUnauthorized, "invalid_credentials")
		return
	}

	var secret [32]byte
	if _, err := rand.Read(secret[:]); err != nil {
		internalError(err)
		return
	}
	token := base64.RawURLEncoding.EncodeToString(secret[:])
	digest := sha256.Sum256([]byte(token))
	expiresAt := time.Now().UTC().Add(24 * time.Hour)
	const insert = `INSERT INTO user_sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`
	if _, err := r.db.ExecContext(req.Context(), insert, digest[:], id, expiresAt); err != nil {
		internalError(err)
		return
	}
	respond(http.StatusOK, map[string]any{
		"access_token": token,
		"token_type":   "Bearer",
		"expires_at":   expiresAt,
		"user":         map[string]string{"full_name": fullName, "mobile": input.Mobile, "email": email},
	})
}
