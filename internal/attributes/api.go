package attributes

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

type attribute struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	SortOrder int32  `json:"sort_order"`
}

type valueData struct {
	Value string  `json:"value"`
	Color *string `json:"color"`
}

type attributeValue struct {
	ID          int64     `json:"id"`
	AttributeID int64     `json:"attribute_id"`
	Value       valueData `json:"value"`
	SortOrder   int32     `json:"sort_order"`
}

var hexColor = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

func RegisterRoutes(mux *http.ServeMux, db *sql.DB, requireAdmin func(http.HandlerFunc) http.HandlerFunc) {
	const root = "/api/admin/product-attributes"
	const item = root + "/{attributeID}"
	const values = item + "/values"
	const value = values + "/{valueID}"

	mux.HandleFunc("GET "+root, requireAdmin(func(w http.ResponseWriter, r *http.Request) {
		list(w, r, db, "attributes", "SELECT id, name, sort_order FROM product_attributes ORDER BY sort_order, id", scanAttribute)
	}))
	mux.HandleFunc("POST "+root, requireAdmin(func(w http.ResponseWriter, r *http.Request) { saveAttribute(w, r, db) }))
	mux.HandleFunc("PUT "+item, requireAdmin(func(w http.ResponseWriter, r *http.Request) { saveAttribute(w, r, db) }))
	mux.HandleFunc("DELETE "+item, requireAdmin(func(w http.ResponseWriter, r *http.Request) {
		id, ok := readID(w, r, "attributeID")
		if ok {
			remove(w, r, db, "DELETE FROM product_attributes WHERE id = $1 RETURNING id", id)
		}
	}))
	mux.HandleFunc("GET "+values, requireAdmin(func(w http.ResponseWriter, r *http.Request) {
		id, ok := readID(w, r, "attributeID")
		if !ok {
			return
		}
		var existingID int64
		err := db.QueryRowContext(r.Context(), "SELECT id FROM product_attributes WHERE id = $1", id).Scan(&existingID)
		if err != nil {
			failDB(w, err, "attribute_not_found", "attribute_in_use")
			return
		}
		list(w, r, db, "values", "SELECT id, attribute_id, value, sort_order FROM product_attribute_values WHERE attribute_id = $1 ORDER BY sort_order, id", scanValue, id)
	}))
	mux.HandleFunc("POST "+values, requireAdmin(func(w http.ResponseWriter, r *http.Request) { saveValue(w, r, db) }))
	mux.HandleFunc("PUT "+value, requireAdmin(func(w http.ResponseWriter, r *http.Request) { saveValue(w, r, db) }))
	mux.HandleFunc("DELETE "+value, requireAdmin(func(w http.ResponseWriter, r *http.Request) {
		attributeID, ok := readID(w, r, "attributeID")
		if !ok {
			return
		}
		id, ok := readID(w, r, "valueID")
		if ok {
			remove(w, r, db, "DELETE FROM product_attribute_values WHERE attribute_id = $1 AND id = $2 RETURNING id", attributeID, id)
		}
	}))
}

type scanner interface {
	Scan(...any) error
}

func scanAttribute(row scanner) (attribute, error) {
	var item attribute
	err := row.Scan(&item.ID, &item.Name, &item.SortOrder)
	return item, err
}

func scanValue(row scanner) (attributeValue, error) {
	var item attributeValue
	var raw []byte
	err := row.Scan(&item.ID, &item.AttributeID, &raw, &item.SortOrder)
	if err == nil {
		err = json.Unmarshal(raw, &item.Value)
	}
	return item, err
}

func list[T any](w http.ResponseWriter, r *http.Request, db *sql.DB, key, query string, scan func(scanner) (T, error), args ...any) {
	rows, err := db.QueryContext(r.Context(), query, args...)
	if err != nil {
		failDB(w, err, "not_found", "conflict")
		return
	}
	defer rows.Close()
	items := []T{}
	for rows.Next() {
		item, err := scan(rows)
		if err != nil {
			failDB(w, err, "not_found", "conflict")
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		failDB(w, err, "not_found", "conflict")
		return
	}
	writeJSON(w, http.StatusOK, map[string][]T{key: items})
}

func saveAttribute(w http.ResponseWriter, r *http.Request, db *sql.DB) {
	var input attribute
	if !decode(w, r, &input) {
		return
	}
	input.Name = strings.TrimSpace(input.Name)
	if !validLabel(input.Name) || input.SortOrder < 0 {
		fail(w, http.StatusBadRequest, "invalid_attribute")
		return
	}
	ctx := r.Context()
	status := http.StatusCreated
	var row *sql.Row
	if r.Method == http.MethodPost {
		row = db.QueryRowContext(ctx, "INSERT INTO product_attributes (name, sort_order) VALUES ($1, $2) RETURNING id, name, sort_order", input.Name, input.SortOrder)
	} else {
		id, ok := readID(w, r, "attributeID")
		if !ok {
			return
		}
		status = http.StatusOK
		row = db.QueryRowContext(ctx, "UPDATE product_attributes SET name = $1, sort_order = $2 WHERE id = $3 RETURNING id, name, sort_order", input.Name, input.SortOrder, id)
	}
	item, err := scanAttribute(row)
	if err != nil {
		failDB(w, err, "attribute_not_found", "attribute_name_exists")
		return
	}
	writeJSON(w, status, item)
}

func saveValue(w http.ResponseWriter, r *http.Request, db *sql.DB) {
	attributeID, ok := readID(w, r, "attributeID")
	if !ok {
		return
	}
	var input attributeValue
	if !decode(w, r, &input) {
		return
	}
	input.Value.Value = strings.TrimSpace(input.Value.Value)
	if !validLabel(input.Value.Value) || input.SortOrder < 0 || (input.Value.Color != nil && !hexColor.MatchString(*input.Value.Color)) {
		fail(w, http.StatusBadRequest, "invalid_attribute_value")
		return
	}
	const valueJSON = "jsonb_build_object('value', $2::text, 'color', $3::text)"
	const columns = " RETURNING id, attribute_id, value, sort_order"
	status := http.StatusCreated
	var row *sql.Row
	if r.Method == http.MethodPost {
		row = db.QueryRowContext(r.Context(), "INSERT INTO product_attribute_values (attribute_id, value, sort_order) VALUES ($1, "+valueJSON+", $4)"+columns,
			attributeID, input.Value.Value, input.Value.Color, input.SortOrder)
	} else {
		id, ok := readID(w, r, "valueID")
		if !ok {
			return
		}
		status = http.StatusOK
		row = db.QueryRowContext(r.Context(), "UPDATE product_attribute_values SET value = "+valueJSON+", sort_order = $4 WHERE attribute_id = $1 AND id = $5"+columns,
			attributeID, input.Value.Value, input.Value.Color, input.SortOrder, id)
	}
	item, err := scanValue(row)
	if err != nil {
		failDB(w, err, "attribute_value_not_found", "attribute_value_exists")
		return
	}
	writeJSON(w, status, item)
}

func remove(w http.ResponseWriter, r *http.Request, db *sql.DB, query string, args ...any) {
	var id int64
	if err := db.QueryRowContext(r.Context(), query, args...).Scan(&id); err != nil {
		failDB(w, err, "not_found", "attribute_in_use")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func validLabel(label string) bool {
	return label != "" && utf8.RuneCountInString(label) <= 120 && !strings.ContainsRune(label, 0)
}

func readID(w http.ResponseWriter, r *http.Request, key string) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue(key), 10, 64)
	if err != nil || id < 1 {
		fail(w, http.StatusBadRequest, "invalid_id")
		return 0, false
	}
	return id, true
}

func decode(w http.ResponseWriter, r *http.Request, input any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(input); err != nil {
		fail(w, http.StatusBadRequest, "invalid_json")
		return false
	}
	if err := decoder.Decode(new(json.RawMessage)); !errors.Is(err, io.EOF) {
		fail(w, http.StatusBadRequest, "invalid_json")
		return false
	}
	return true
}

func failDB(w http.ResponseWriter, err error, missing, conflict string) {
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, http.StatusNotFound, missing)
		return
	}
	var dbErr *pq.Error
	if errors.As(err, &dbErr) {
		switch dbErr.Code {
		case "23505":
			fail(w, http.StatusConflict, conflict)
			return
		case "23503":
			if conflict == "attribute_value_exists" {
				fail(w, http.StatusNotFound, "attribute_not_found")
			} else {
				fail(w, http.StatusConflict, conflict)
			}
			return
		}
	}
	log.Printf("product attributes: %v", err)
	fail(w, http.StatusInternalServerError, "internal_error")
}

func fail(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]string{"error": code})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
