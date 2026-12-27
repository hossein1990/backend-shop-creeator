package users

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

func (r *Repository) Register(w http.ResponseWriter, req *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	fail := func(status int, code string) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": code})
	}

	var input struct {
		Mobile    string `json:"mobile"`
		FirstName string `json:"first_name"`
		LastName  string `json:"last_name"`
		Password  string `json:"password"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, req.Body, 4096))
	if err := decoder.Decode(&input); err != nil || decoder.Decode(new(any)) != io.EOF {
		fail(http.StatusBadRequest, "invalid_body")
		return
	}

	firstName := strings.TrimSpace(input.FirstName)
	lastName := strings.TrimSpace(input.LastName)
	if firstName == "" || lastName == "" {
		fail(http.StatusBadRequest, "invalid_name")
		return
	}
	mobile := strings.TrimSpace(input.Mobile)
	if !mobilePattern.MatchString(mobile) {
		fail(http.StatusBadRequest, "invalid_mobile")
		return
	}
	if utf8.RuneCountInString(input.Password) < 8 || len(input.Password) > 72 {
		fail(http.StatusBadRequest, "invalid_password")
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		log.Printf("registration password hashing failed: %v", err)
		fail(http.StatusInternalServerError, "internal_error")
		return
	}
	passwordHash := string(hash)
	user, err := r.create(req.Context(), firstName+" "+lastName, mobile, &passwordHash, true)
	switch {
	case errors.Is(err, ErrInvalidName):
		fail(http.StatusBadRequest, "invalid_name")
	case errors.Is(err, ErrMobileTaken):
		fail(http.StatusConflict, "mobile_already_registered")
	case err != nil:
		log.Printf("registration failed: %v", err)
		fail(http.StatusInternalServerError, "internal_error")
	default:
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":        user.ID,
			"full_name": user.FullName,
			"mobile":    user.Mobile,
			"user_type": user.UserType,
			"active":    user.Active,
		})
	}
}
