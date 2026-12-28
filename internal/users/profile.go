package users

import (
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/mail"
	"strings"
)

func (r *Repository) UpdateProfile(w http.ResponseWriter, req *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	fail := func(status int, code string) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": code})
	}

	parts := strings.Fields(req.Header.Get("Authorization"))
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || len(parts[1]) != 43 {
		fail(http.StatusUnauthorized, "invalid_session")
		return
	}
	digest := sha256.Sum256([]byte(parts[1]))

	var input struct {
		FirstName *string `json:"first_name"`
		LastName  *string `json:"last_name"`
		Email     *string `json:"email"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, req.Body, 4096))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil || decoder.Decode(new(any)) != io.EOF {
		fail(http.StatusBadRequest, "invalid_body")
		return
	}

	var fullName *string
	if input.FirstName != nil || input.LastName != nil {
		if input.FirstName == nil || input.LastName == nil {
			fail(http.StatusBadRequest, "invalid_name")
			return
		}
		firstName := strings.TrimSpace(*input.FirstName)
		lastName := strings.TrimSpace(*input.LastName)
		name := firstName + " " + lastName
		if firstName == "" || lastName == "" || !validFullName(name) {
			fail(http.StatusBadRequest, "invalid_name")
			return
		}
		fullName = &name
	}
	if input.Email != nil {
		*input.Email = strings.TrimSpace(*input.Email)
		if email := *input.Email; email != "" {
			address, err := mail.ParseAddress(email)
			if err != nil || address.Address != email || len(email) > 254 {
				fail(http.StatusBadRequest, "invalid_email")
				return
			}
		}
	}
	if fullName == nil && input.Email == nil {
		fail(http.StatusBadRequest, "no_fields")
		return
	}

	const update = `
		UPDATE users AS account
		SET full_name = COALESCE($2, account.full_name),
		    email = CASE WHEN $3::text IS NULL THEN account.email ELSE NULLIF($3, '') END
		WHERE account.active AND EXISTS (
		    SELECT 1 FROM user_sessions
		    WHERE token_hash = $1 AND user_id = account.id AND expires_at > now()
		)
		RETURNING account.full_name, account.mobile, COALESCE(account.email, '')`
	var name, mobile, email string
	err := r.db.QueryRowContext(req.Context(), update, digest[:], fullName, input.Email).
		Scan(&name, &mobile, &email)
	if errors.Is(err, sql.ErrNoRows) {
		fail(http.StatusUnauthorized, "invalid_session")
		return
	}
	if err != nil {
		log.Printf("update profile: %v", err)
		fail(http.StatusInternalServerError, "internal_error")
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]string{"full_name": name, "mobile": mobile, "email": email})
}
