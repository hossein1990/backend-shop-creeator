package homepage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"
	"time"

	"avin-style/backend/internal/categories"
)

type layout struct {
	Draft       json.RawMessage `json:"draft_sections"`
	Published   json.RawMessage `json:"published_sections"`
	UpdatedAt   time.Time       `json:"updated_at"`
	PublishedAt *time.Time      `json:"published_at"`
}

const layoutColumns = "draft_sections,published_sections,updated_at,published_at"

func RegisterRoutes(mux *http.ServeMux, db *sql.DB, admin func(http.HandlerFunc) http.HandlerFunc) {
	mux.HandleFunc("GET /api/admin/homepage", admin(func(w http.ResponseWriter, r *http.Request) {
		writeLayout(w, db.QueryRowContext(r.Context(), "SELECT "+layoutColumns+" FROM homepage_layouts WHERE id=1"))
	}))
	mux.HandleFunc("PUT /api/admin/homepage/draft", admin(func(w http.ResponseWriter, r *http.Request) { saveDraft(w, r, db) }))
	mux.HandleFunc("POST /api/admin/homepage/publish", admin(func(w http.ResponseWriter, r *http.Request) { publish(w, r, db) }))
	mux.HandleFunc("POST /api/admin/homepage/media", admin(func(w http.ResponseWriter, r *http.Request) { upload(w, r, db) }))
	mux.HandleFunc("GET /api/homepage", func(w http.ResponseWriter, r *http.Request) {
		var sections []byte
		var publishedAt *time.Time
		err := db.QueryRowContext(r.Context(), "SELECT published_sections,published_at FROM homepage_layouts WHERE id=1").Scan(&sections, &publishedAt)
		if err != nil {
			failed(w, err)
			return
		}
		publicSections, err := resolveLinks(r.Context(), db, sections)
		if err != nil {
			failed(w, err)
			return
		}
		write(w, http.StatusOK, map[string]any{"sections": publicSections, "published_at": publishedAt})
	})
	mux.HandleFunc("GET /api/homepage/media/{id}", func(w http.ResponseWriter, r *http.Request) { serveMedia(w, r, db) })
}

func saveDraft(w http.ResponseWriter, r *http.Request, db *sql.DB) {
	var input struct {
		Sections json.RawMessage `json:"sections"`
	}
	if !decode(w, r, &input, 256<<10) {
		return
	}
	if _, err := validateLayout(r.Context(), db, input.Sections, false); err != nil {
		validationError(w, err)
		return
	}
	writeLayout(w, db.QueryRowContext(r.Context(), `UPDATE homepage_layouts SET draft_sections=$1::jsonb,updated_at=now()
		WHERE id=1 RETURNING `+layoutColumns, string(input.Sections)))
}

func publish(w http.ResponseWriter, r *http.Request, db *sql.DB) {
	ctx := r.Context()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		failed(w, err)
		return
	}
	defer tx.Rollback()
	var draft []byte
	if err = tx.QueryRowContext(ctx, "SELECT draft_sections FROM homepage_layouts WHERE id=1 FOR UPDATE").Scan(&draft); err != nil {
		failed(w, err)
		return
	}
	sections, err := validateLayout(ctx, tx, draft, true)
	if err != nil {
		validationError(w, err)
		return
	}
	data, err := json.Marshal(sections)
	if err != nil {
		failed(w, err)
		return
	}
	result, err := scanLayout(tx.QueryRowContext(ctx, `UPDATE homepage_layouts SET published_sections=$1::jsonb,published_at=now()
		WHERE id=1 RETURNING `+layoutColumns, string(data)))
	if err != nil {
		failed(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		failed(w, err)
		return
	}
	write(w, http.StatusOK, result)
}

func scanLayout(row *sql.Row) (layout, error) {
	var result layout
	var draft, published []byte
	err := row.Scan(&draft, &published, &result.UpdatedAt, &result.PublishedAt)
	result.Draft, result.Published = draft, published
	return result, err
}

func writeLayout(w http.ResponseWriter, row *sql.Row) {
	result, err := scanLayout(row)
	if err != nil {
		failed(w, err)
		return
	}
	write(w, http.StatusOK, result)
}

func upload(w http.ResponseWriter, r *http.Request, db *sql.DB) {
	var input struct {
		Image string `json:"image"`
	}
	if !decode(w, r, &input, 2<<20) {
		return
	}
	content, kind, ok := categories.DecodeImage(input.Image)
	if !ok {
		write(w, http.StatusBadRequest, map[string]string{"error": "invalid_image"})
		return
	}
	var id int64
	if err := db.QueryRowContext(r.Context(), `INSERT INTO homepage_media (content_type,content) VALUES ($1,$2) RETURNING id`, kind, content).Scan(&id); err != nil {
		failed(w, err)
		return
	}
	write(w, http.StatusCreated, map[string]any{"id": id, "url": "/api/homepage/media/" + strconv.FormatInt(id, 10)})
}

func serveMedia(w http.ResponseWriter, r *http.Request, db *sql.DB) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		http.NotFound(w, r)
		return
	}
	var kind string
	var content []byte
	err = db.QueryRowContext(r.Context(), "SELECT content_type,content FROM homepage_media WHERE id=$1", id).Scan(&kind, &content)
	if errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		failed(w, err)
		return
	}
	w.Header().Set("Content-Type", kind)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = w.Write(content)
}

type queryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func decode(w http.ResponseWriter, r *http.Request, input any, limit int64) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	decoder.DisallowUnknownFields()
	if decoder.Decode(input) != nil || !errors.Is(decoder.Decode(new(json.RawMessage)), io.EOF) {
		write(w, http.StatusBadRequest, map[string]string{"error": "invalid_json"})
		return false
	}
	return true
}

func validationError(w http.ResponseWriter, err error) {
	var problem invalidLayout
	if errors.As(err, &problem) {
		write(w, http.StatusBadRequest, problem)
		return
	}
	failed(w, err)
}

func failed(w http.ResponseWriter, err error) {
	log.Printf("homepage: %v", err)
	write(w, http.StatusInternalServerError, map[string]string{"error": "internal_error"})
}

func write(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}
