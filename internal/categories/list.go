package categories

import (
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"strconv"
)

type category struct {
	ID          int64   `json:"id"`
	ParentID    *int64  `json:"parent_id"`
	Name        string  `json:"name"`
	Slug        string  `json:"slug"`
	Description string  `json:"description"`
	ImageURL    *string `json:"image_url"`
}

func list(db *sql.DB, w http.ResponseWriter, req *http.Request) {
	params := req.URL.Query()
	limit, offset := 50, 0
	var err error
	if params.Has("limit") {
		limit, err = strconv.Atoi(params.Get("limit"))
		if err != nil || limit < 1 || limit > 100 {
			http.Error(w, "limit must be between 1 and 100", http.StatusBadRequest)
			return
		}
	}
	if params.Has("offset") {
		offset, err = strconv.Atoi(params.Get("offset"))
		if err != nil || offset < 0 {
			http.Error(w, "offset must be a non-negative integer", http.StatusBadRequest)
			return
		}
	}
	items, err := loadCategories(db, req, limit+1, offset)
	if err != nil {
		log.Printf("list product categories: %v", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	hasMore := len(items) > limit
	if hasMore {
		items = items[:limit]
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"categories": items, "limit": limit, "offset": offset, "has_more": hasMore,
	})
}

func loadCategories(db *sql.DB, req *http.Request, limit, offset int) ([]category, error) {
	const query = `
		SELECT id, parent_id, name, slug, description, ` + imageURLColumn + `
		FROM product_categories ORDER BY id LIMIT $1 OFFSET $2`
	rows, err := db.QueryContext(req.Context(), query, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]category, 0, limit)
	for rows.Next() {
		var item category
		if err := rows.Scan(&item.ID, &item.ParentID, &item.Name,
			&item.Slug, &item.Description, &item.ImageURL); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
