package shipping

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

	"avin-style/backend/internal/categories"
)

type method struct {
	ID          int64   `json:"id"`
	Name        string  `json:"name"`
	SortOrder   int32   `json:"sort_order"`
	Cost        int64   `json:"cost_amount"`
	Description string  `json:"description"`
	Active      bool    `json:"is_active"`
	Icon        *string `json:"icon"`
	IconURL     *string `json:"icon_url"`
}

const columns = `id,name,sort_order,cost_amount,description,is_active,
	CASE WHEN NOT starts_with(icon,'data:') THEN icon END,
	CASE WHEN starts_with(icon,'data:') THEN '/api/shipping-method-icons/' || id::text END`

var iconKey = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

func RegisterRoutes(mux *http.ServeMux, db *sql.DB, admin func(http.HandlerFunc) http.HandlerFunc) {
	const root = "/api/admin/shipping-methods"
	mux.HandleFunc("GET "+root, admin(func(w http.ResponseWriter, r *http.Request) { list(w, r, db, false) }))
	mux.HandleFunc("GET /api/shipping-methods", func(w http.ResponseWriter, r *http.Request) { list(w, r, db, true) })
	mux.HandleFunc("GET /api/shipping-method-icons/{id}", func(w http.ResponseWriter, r *http.Request) { serveIcon(w, r, db) })
	mux.HandleFunc("POST "+root, admin(func(w http.ResponseWriter, r *http.Request) { save(w, r, db) }))
	mux.HandleFunc("PUT "+root+"/{id}", admin(func(w http.ResponseWriter, r *http.Request) { save(w, r, db) }))
	mux.HandleFunc("DELETE "+root+"/{id}", admin(func(w http.ResponseWriter, r *http.Request) {
		id, ok := readID(w, r)
		if !ok {
			return
		}
		err := db.QueryRowContext(r.Context(), `DELETE FROM shipping_methods WHERE id=$1 RETURNING id`, id).Scan(&id)
		if err != nil {
			failDB(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
}

type scanner interface{ Scan(...any) error }

func scan(row scanner) (method, error) {
	var item method
	err := row.Scan(&item.ID, &item.Name, &item.SortOrder, &item.Cost, &item.Description, &item.Active, &item.Icon, &item.IconURL)
	return item, err
}

func list(w http.ResponseWriter, r *http.Request, db *sql.DB, activeOnly bool) {
	rows, err := db.QueryContext(r.Context(), `SELECT `+columns+` FROM shipping_methods
		WHERE NOT $1 OR is_active ORDER BY sort_order,id`, activeOnly)
	if err != nil {
		failDB(w, err)
		return
	}
	defer rows.Close()
	items := []method{}
	for rows.Next() {
		item, err := scan(rows)
		if err != nil {
			failDB(w, err)
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		failDB(w, err)
		return
	}
	write(w, http.StatusOK, map[string][]method{"shipping_methods": items})
}

func save(w http.ResponseWriter, r *http.Request, db *sql.DB) {
	item := struct {
		method
		KeepIcon bool `json:"keep_icon"`
	}{method: method{Active: true}}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&item) != nil || !errors.Is(decoder.Decode(new(json.RawMessage)), io.EOF) {
		fail(w, http.StatusBadRequest, "invalid_json")
		return
	}
	item.Name = strings.TrimSpace(item.Name)
	if item.Name == "" || utf8.RuneCountInString(item.Name) > 120 || item.SortOrder < 0 || item.Cost < 0 ||
		utf8.RuneCountInString(item.Description) > 4000 || strings.ContainsRune(item.Name+item.Description, 0) {
		fail(w, http.StatusBadRequest, "invalid_shipping_method")
		return
	}
	if item.Icon != nil && (len(*item.Icon) > 80 || !iconKey.MatchString(*item.Icon)) {
		if _, _, ok := categories.DecodeImage(*item.Icon); !ok {
			fail(w, http.StatusBadRequest, "invalid_shipping_icon")
			return
		}
	}
	ctx := r.Context()
	status := http.StatusCreated
	var row *sql.Row
	if r.Method == http.MethodPost {
		row = db.QueryRowContext(ctx, `INSERT INTO shipping_methods (name,sort_order,cost_amount,description,is_active,icon)
			VALUES ($1,$2,$3,$4,$5,$6) RETURNING `+columns, item.Name, item.SortOrder, item.Cost, item.Description, item.Active, item.Icon)
	} else {
		id, ok := readID(w, r)
		if !ok {
			return
		}
		status = http.StatusOK
		row = db.QueryRowContext(ctx, `UPDATE shipping_methods SET name=$1,sort_order=$2,cost_amount=$3,description=$4,is_active=$5,
			icon=CASE WHEN $8 THEN icon ELSE $6 END WHERE id=$7 RETURNING `+columns,
			item.Name, item.SortOrder, item.Cost, item.Description, item.Active, item.Icon, id, item.KeepIcon)
	}
	saved, err := scan(row)
	if err != nil {
		failDB(w, err)
		return
	}
	write(w, status, saved)
}

func serveIcon(w http.ResponseWriter, r *http.Request, db *sql.DB) {
	id, ok := readID(w, r)
	if !ok {
		return
	}
	var value string
	err := db.QueryRowContext(r.Context(), `SELECT icon FROM shipping_methods WHERE id=$1 AND starts_with(icon,'data:')`, id).Scan(&value)
	if err != nil {
		failDB(w, err)
		return
	}
	data, contentType, ok := categories.DecodeImage(value)
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(data)
}

func readID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		fail(w, http.StatusBadRequest, "invalid_id")
		return 0, false
	}
	return id, true
}

func failDB(w http.ResponseWriter, err error) {
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, http.StatusNotFound, "shipping_method_not_found")
		return
	}
	log.Printf("shipping methods: %v", err)
	fail(w, http.StatusInternalServerError, "internal_error")
}

func fail(w http.ResponseWriter, status int, code string) {
	write(w, status, map[string]string{"error": code})
}

func write(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
