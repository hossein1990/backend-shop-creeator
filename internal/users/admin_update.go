package users

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"regexp"
	"strings"

	"github.com/lib/pq"
)

var userIDPattern = regexp.MustCompile(`^[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}$`)

func (r *Repository) UpdateUser(w http.ResponseWriter, req *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	fail := func(status int, code string) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": code})
	}

	id := req.PathValue("id")
	if !userIDPattern.MatchString(id) {
		fail(http.StatusBadRequest, "invalid_user_id")
		return
	}
	var input struct {
		FullName *string `json:"full_name"`
		Mobile   *string `json:"mobile"`
		UserType *int16  `json:"user_type"`
		Active   *bool   `json:"active"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, req.Body, 4096))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil || decoder.Decode(new(any)) != io.EOF {
		fail(http.StatusBadRequest, "invalid_body")
		return
	}
	if input.FullName == nil && input.Mobile == nil && input.UserType == nil && input.Active == nil {
		fail(http.StatusBadRequest, "no_fields")
		return
	}
	if input.FullName != nil {
		*input.FullName = strings.TrimSpace(*input.FullName)
		if !validFullName(*input.FullName) {
			fail(http.StatusBadRequest, "invalid_name")
			return
		}
	}
	if input.Mobile != nil {
		*input.Mobile = strings.TrimSpace(*input.Mobile)
		if !mobilePattern.MatchString(*input.Mobile) {
			fail(http.StatusBadRequest, "invalid_mobile")
			return
		}
	}
	if input.UserType != nil && *input.UserType != 0 && *input.UserType != 1 {
		fail(http.StatusBadRequest, "invalid_user_type")
		return
	}

	const statement = `
		UPDATE users SET
		    full_name = COALESCE($2, full_name),
		    mobile = COALESCE($3, mobile),
		    user_type = COALESCE($4, user_type),
		    active = COALESCE($5, active)
		WHERE id = $1
		RETURNING id, full_name, mobile, user_type, active, created_at`
	var user adminUserRow
	err := r.db.QueryRowContext(req.Context(), statement, id, input.FullName, input.Mobile, input.UserType, input.Active).
		Scan(&user.ID, &user.FullName, &user.Mobile, &user.UserType, &user.Active, &user.CreatedAt)
	var dbError *pq.Error
	switch {
	case errors.Is(err, sql.ErrNoRows):
		fail(http.StatusNotFound, "user_not_found")
	case errors.As(err, &dbError) && dbError.Code == "23505" && dbError.Constraint == "users_mobile_key":
		fail(http.StatusConflict, "mobile_already_registered")
	case err != nil:
		log.Printf("update user: %v", err)
		fail(http.StatusInternalServerError, "internal_error")
	default:
		_ = json.NewEncoder(w).Encode(user)
	}
}
