package brands

import (
	"context"
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"strconv"
)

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

	items, err := loadBrands(req.Context(), db, limit+1, offset)
	if err != nil {
		log.Printf("list brands: %v", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	hasMore := len(items) > limit
	if hasMore {
		items = items[:limit]
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"brands": items, "limit": limit, "offset": offset, "has_more": hasMore,
	})
}

func loadBrands(ctx context.Context, db *sql.DB, limit, offset int) ([]Brand, error) {
	const query = `
		SELECT id, name_fa, name_en, slug, logo_text, description, status, created_at, updated_at
		FROM brands ORDER BY id LIMIT $1 OFFSET $2`
	rows, err := db.QueryContext(ctx, query, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]Brand, 0, limit)
	for rows.Next() {
		var item Brand
		if err := rows.Scan(&item.ID, &item.NameFa, &item.NameEn, &item.Slug, &item.LogoText,
			&item.Description, &item.Status, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
