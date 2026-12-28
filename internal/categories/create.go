package categories

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/lib/pq"
)

var slugPattern = regexp.MustCompile(`^[\pL\pN][\pL\pM\pN]*(?:-[\pL\pN][\pL\pM\pN]*)*$`)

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
			fail(http.StatusBadRequest, "invalid_category_id")
			return
		}
	}
	var input struct {
		Name        string  `json:"name"`
		Slug        string  `json:"slug"`
		ParentID    *int64  `json:"parent_id"`
		Description string  `json:"description"`
		ImageURL    *string `json:"image_url"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, req.Body, 2*maxImageBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil || decoder.Decode(new(any)) != io.EOF {
		fail(http.StatusBadRequest, "invalid_body")
		return
	}
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" || strings.ContainsRune(input.Name, 0) || utf8.RuneCountInString(input.Name) > 120 {
		fail(http.StatusBadRequest, "invalid_name")
		return
	}
	input.Slug = strings.ToLower(strings.TrimSpace(input.Slug))
	if utf8.RuneCountInString(input.Slug) > 120 || !slugPattern.MatchString(input.Slug) {
		fail(http.StatusBadRequest, "invalid_slug")
		return
	}
	if input.ParentID != nil && *input.ParentID < 1 {
		fail(http.StatusBadRequest, "invalid_parent_id")
		return
	}
	input.Description = strings.TrimSpace(input.Description)
	if strings.ContainsRune(input.Description, 0) || utf8.RuneCountInString(input.Description) > 4000 {
		fail(http.StatusBadRequest, "invalid_description")
		return
	}
	imageChanged := input.ImageURL != nil
	if imageChanged {
		value := strings.TrimSpace(*input.ImageURL)
		if value == "" {
			input.ImageURL = nil
		} else if !validImageURL(value) {
			fail(http.StatusBadRequest, "invalid_image_url")
			return
		} else {
			input.ImageURL = &value
		}
	}

	const insert = `
		INSERT INTO product_categories (name, slug, parent_id, description, image_url)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, parent_id, name, slug, description, ` + imageURLColumn
	var item category
	args := []any{input.Name, input.Slug, input.ParentID, input.Description, input.ImageURL}
	var err error
	status := http.StatusCreated
	if updating {
		status = http.StatusOK
		err = updateCategory(db, req, &item, id, input.ParentID, append(args, id, imageChanged))
	} else {
		err = scanCategory(db.QueryRowContext(req.Context(), insert, args...), &item)
	}
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			fail(http.StatusNotFound, "category_not_found")
			return
		}
		if errors.Is(err, errCategoryCycle) {
			fail(http.StatusBadRequest, "invalid_parent_cycle")
			return
		}
		var pqErr *pq.Error
		if errors.As(err, &pqErr) {
			switch pqErr.Constraint {
			case "product_categories_slug_key":
				fail(http.StatusConflict, "slug_already_exists")
				return
			case "product_categories_parent_id_fkey":
				fail(http.StatusNotFound, "parent_not_found")
				return
			}
		}
		log.Printf("save product category: %v", err)
		fail(http.StatusInternalServerError, "internal_error")
		return
	}
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(item)
}

var errCategoryCycle = errors.New("category parent would create a cycle")

func updateCategory(db *sql.DB, req *http.Request, item *category, id int64, parentID *int64, args []any) error {
	ctx := req.Context()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Serialize parent changes so two concurrent edits cannot form a cycle.
	if _, err := tx.ExecContext(ctx, "LOCK TABLE product_categories IN SHARE ROW EXCLUSIVE MODE"); err != nil {
		return err
	}
	if parentID != nil {
		const cycle = `
			WITH RECURSIVE ancestors AS (
				SELECT id, parent_id FROM product_categories WHERE id = $1
				UNION
				SELECT c.id, c.parent_id FROM product_categories c JOIN ancestors a ON c.id = a.parent_id
			)
			SELECT EXISTS (SELECT 1 FROM ancestors WHERE id = $2)`
		var cyclic bool
		if err := tx.QueryRowContext(ctx, cycle, *parentID, id).Scan(&cyclic); err != nil {
			return err
		}
		if cyclic {
			return errCategoryCycle
		}
	}
	const update = `
		UPDATE product_categories SET name = $1, slug = $2, parent_id = $3, description = $4,
		    image_url = CASE WHEN $7 THEN $5 ELSE image_url END
		WHERE id = $6 RETURNING id, parent_id, name, slug, description, ` + imageURLColumn
	if err := scanCategory(tx.QueryRowContext(ctx, update, args...), item); err != nil {
		return err
	}
	return tx.Commit()
}

func scanCategory(row *sql.Row, item *category) error {
	return row.Scan(&item.ID, &item.ParentID, &item.Name, &item.Slug, &item.Description, &item.ImageURL)
}

func validImageURL(value string) bool {
	if strings.HasPrefix(value, "data:") {
		_, _, ok := decodeCategoryImage(value)
		return ok
	}
	if len(value) > 2048 || strings.Contains(value, "\\") {
		return false
	}
	parsed, err := url.Parse(value)
	if err != nil {
		return false
	}
	if strings.HasPrefix(value, "/") && !strings.HasPrefix(value, "//") {
		return parsed.Host == "" && parsed.Scheme == ""
	}
	return (parsed.Scheme == "https" || parsed.Scheme == "http") && parsed.Hostname() != "" && parsed.User == nil
}
