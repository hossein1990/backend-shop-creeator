package brands

import (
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

	"github.com/lib/pq"
)

var brandSlugPattern = regexp.MustCompile(`^[\pL\pN][\pL\pM\pN]*(?:-[\pL\pN][\pL\pM\pN]*)*$`)

func save(db *sql.DB, w http.ResponseWriter, req *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	fail := func(status int, code string) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": code})
	}
	var id int64
	updating := req.Method == http.MethodPut
	if updating {
		var err error
		id, err = strconv.ParseInt(req.PathValue("id"), 10, 64)
		if err != nil || id < 1 {
			fail(http.StatusBadRequest, "invalid_brand_id")
			return
		}
	}
	var input struct {
		NameFa      string `json:"name_fa"`
		NameEn      string `json:"name_en"`
		Slug        string `json:"slug"`
		LogoText    string `json:"logo_text"`
		Description string `json:"description"`
		Status      string `json:"status"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, req.Body, 32768))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil || decoder.Decode(new(any)) != io.EOF {
		fail(http.StatusBadRequest, "invalid_body")
		return
	}
	for _, field := range []struct {
		value *string
		max   int
		code  string
	}{
		{&input.NameFa, 120, "invalid_name_fa"},
		{&input.NameEn, 120, "invalid_name_en"},
		{&input.LogoText, 40, "invalid_logo_text"},
		{&input.Description, 4000, "invalid_description"},
	} {
		*field.value = strings.TrimSpace(*field.value)
		if strings.ContainsRune(*field.value, 0) || utf8.RuneCountInString(*field.value) > field.max {
			fail(http.StatusBadRequest, field.code)
			return
		}
	}
	if input.NameFa == "" {
		fail(http.StatusBadRequest, "invalid_name_fa")
		return
	}
	input.Slug = strings.ToLower(strings.TrimSpace(input.Slug))
	if utf8.RuneCountInString(input.Slug) > 120 || !brandSlugPattern.MatchString(input.Slug) {
		fail(http.StatusBadRequest, "invalid_slug")
		return
	}
	if input.Status == "" {
		input.Status = "active"
	}
	if input.Status != "active" && input.Status != "inactive" {
		fail(http.StatusBadRequest, "invalid_status")
		return
	}

	const returning = ` RETURNING id, name_fa, name_en, slug, logo_text, description, status, created_at, updated_at`
	const insert = `
		INSERT INTO brands (name_fa, name_en, slug, logo_text, description, status)
		VALUES ($1, NULLIF($2, ''), $3, NULLIF($4, ''), $5, $6)`
	const update = `
		UPDATE brands SET name_fa = $1, name_en = NULLIF($2, ''), slug = $3,
		   logo_text = NULLIF($4, ''), description = $5, status = $6, updated_at = now()
		WHERE id = $7`
	statement, status := insert, http.StatusCreated
	args := []any{input.NameFa, input.NameEn, input.Slug, input.LogoText, input.Description, input.Status}
	if updating {
		statement, status = update, http.StatusOK
		args = append(args, id)
	}
	var brand Brand
	err := db.QueryRowContext(req.Context(), statement+returning, args...).Scan(&brand.ID, &brand.NameFa, &brand.NameEn,
		&brand.Slug, &brand.LogoText, &brand.Description, &brand.Status, &brand.CreatedAt, &brand.UpdatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			fail(http.StatusNotFound, "brand_not_found")
			return
		}
		var dbErr *pq.Error
		if errors.As(err, &dbErr) && dbErr.Constraint == "brands_slug_key" {
			fail(http.StatusConflict, "slug_already_exists")
			return
		}
		log.Printf("save brand: %v", err)
		fail(http.StatusInternalServerError, "internal_error")
		return
	}
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(brand)
}
