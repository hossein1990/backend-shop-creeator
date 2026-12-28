package addresses

import (
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

var mobilePattern = regexp.MustCompile(`^[+][1-9][0-9]{1,14}$`)

func saveAddress(db *sql.DB, w http.ResponseWriter, req *http.Request, adminAuthorized bool) {
	create := req.Method == http.MethodPost
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	fail := func(status int, code string) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": code})
	}
	internal := func(err error) {
		log.Printf("update address: %v", err)
		fail(http.StatusInternalServerError, "internal_error")
	}
	var digest [32]byte
	if !adminAuthorized {
		parts := strings.Fields(req.Header.Get("Authorization"))
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || len(parts[1]) != 43 {
			fail(http.StatusUnauthorized, "invalid_session")
			return
		}
		digest = sha256.Sum256([]byte(parts[1]))
	}
	var id int64
	if !create {
		var err error
		id, err = strconv.ParseInt(req.PathValue("id"), 10, 64)
		if err != nil || id < 1 {
			fail(http.StatusBadRequest, "invalid_address_id")
			return
		}
	}

	var input struct {
		RecipientName   *string `json:"recipient_name"`
		RecipientMobile *string `json:"recipient_mobile"`
		Province        *string `json:"province"`
		City            *string `json:"city"`
		PostalCode      *string `json:"postal_code"`
		AddressLine     *string `json:"address_line"`
		IsDefault       *bool   `json:"is_default"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, req.Body, 8192))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil || decoder.Decode(new(any)) != io.EOF {
		fail(http.StatusBadRequest, "invalid_body")
		return
	}
	fields := []struct {
		value *string
		max   int
		code  string
	}{
		{input.RecipientName, 120, "invalid_recipient_name"},
		{input.RecipientMobile, 16, "invalid_recipient_mobile"},
		{input.Province, 100, "invalid_province"},
		{input.City, 100, "invalid_city"},
		{input.PostalCode, 20, "invalid_postal_code"},
		{input.AddressLine, 500, "invalid_address_line"},
	}
	changed := input.IsDefault != nil
	for _, field := range fields {
		if field.value == nil {
			if create {
				fail(http.StatusBadRequest, field.code)
				return
			}
			continue
		}
		changed = true
		value := strings.TrimSpace(*field.value)
		if value == "" || strings.ContainsRune(value, 0) || utf8.RuneCountInString(value) > field.max {
			fail(http.StatusBadRequest, field.code)
			return
		}
		*field.value = value
	}
	if input.RecipientMobile != nil && !mobilePattern.MatchString(*input.RecipientMobile) {
		fail(http.StatusBadRequest, "invalid_recipient_mobile")
		return
	}
	if !changed {
		fail(http.StatusBadRequest, "no_fields")
		return
	}

	ctx := req.Context()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		internal(err)
		return
	}
	defer tx.Rollback()

	// Serialize changes for this owner so switching the default is atomic.
	var userID int64
	const sessionQuery = `
		SELECT account.id FROM user_sessions AS session
		JOIN users AS account ON account.id = session.user_id
		WHERE session.token_hash = $1 AND session.expires_at > now() AND account.active
		FOR UPDATE OF account`
	if adminAuthorized {
		const ownerQuery = `
			SELECT account.id FROM user_addresses AS address
			JOIN users AS account ON account.id = address.user_id
			WHERE address.id = $1 FOR UPDATE OF account`
		err = tx.QueryRowContext(ctx, ownerQuery, id).Scan(&userID)
	} else {
		err = tx.QueryRowContext(ctx, sessionQuery, digest[:]).Scan(&userID)
	}
	if errors.Is(err, sql.ErrNoRows) {
		if adminAuthorized {
			fail(http.StatusNotFound, "address_not_found")
		} else {
			fail(http.StatusUnauthorized, "invalid_session")
		}
		return
	}
	if err != nil {
		internal(err)
		return
	}

	if input.IsDefault != nil && *input.IsDefault {
		const clearDefault = `
			UPDATE user_addresses SET is_default = false, updated_at = now()
			WHERE user_id = $1 AND id <> $2 AND is_default`
		if _, err := tx.ExecContext(ctx, clearDefault, userID, id); err != nil {
			internal(err)
			return
		}
	}
	const update = `
		UPDATE user_addresses SET
		    recipient_name = COALESCE($3, recipient_name),
		    recipient_mobile = COALESCE($4, recipient_mobile),
		    province = COALESCE($5, province),
		    city = COALESCE($6, city),
		    postal_code = COALESCE($7, postal_code),
		    address_line = COALESCE($8, address_line),
		    is_default = COALESCE($9, is_default),
		    updated_at = now()
		WHERE id = $1 AND user_id = $2`
	const returning = ` RETURNING id, recipient_name, recipient_mobile, province, city, postal_code,
		address_line, is_default, created_at, updated_at`
	const insert = `
		INSERT INTO user_addresses (user_id, recipient_name, recipient_mobile, province, city,
		    postal_code, address_line, is_default)
		VALUES ($1, $2, $3, $4, $5, $6, $7, COALESCE($8, false))`
	values := []any{userID, input.RecipientName, input.RecipientMobile, input.Province,
		input.City, input.PostalCode, input.AddressLine, input.IsDefault}
	statement := insert
	if !create {
		statement = update
		values = append([]any{id}, values...)
	}
	var address Address
	err = tx.QueryRowContext(ctx, statement+returning, values...).
		Scan(&address.ID, &address.RecipientName, &address.RecipientMobile, &address.Province,
			&address.City, &address.PostalCode, &address.AddressLine, &address.IsDefault,
			&address.CreatedAt, &address.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		fail(http.StatusNotFound, "address_not_found")
		return
	}
	if err != nil {
		internal(err)
		return
	}
	if err := tx.Commit(); err != nil {
		internal(err)
		return
	}
	if create {
		w.WriteHeader(http.StatusCreated)
	}
	_ = json.NewEncoder(w).Encode(address)
}
