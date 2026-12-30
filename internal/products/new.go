package products

import (
	"database/sql"
	"net/http"
	"strconv"
)

type newProduct struct {
	ID         int64   `json:"id"`
	Name       string  `json:"name"`
	Slug       string  `json:"slug"`
	Image      *string `json:"image"`
	Price      *int64  `json:"price_amount"`
	FinalPrice *int64  `json:"final_price_amount"`
}

func listNewProducts(w http.ResponseWriter, r *http.Request, db *sql.DB) {
	listPublicProductCards(w, r, db, nil, false)
}

func listPublicProductCards(w http.ResponseWriter, r *http.Request, db *sql.DB, categoryID *int64, specialOnly bool) {
	limit := 4
	if raw := r.URL.Query().Get("limit"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 || value > 100 {
			respond(w, http.StatusBadRequest, map[string]string{"error": "invalid_limit"})
			return
		}
		limit = value
	}
	const query = `WITH RECURSIVE category_tree(id) AS (
			SELECT id FROM product_categories WHERE id=$2::bigint
			UNION
			SELECT c.id FROM product_categories c JOIN category_tree parent ON c.parent_id=parent.id
		)
		SELECT p.id,p.name,p.slug,` + productThumbnail + `,v.price_amount,v.final_price
		FROM products p ` + productListPricing + `
		WHERE p.status='published' AND p.deleted_at IS NULL
			AND (NOT $3 OR p.is_special_offer)
			AND ($2::bigint IS NULL OR EXISTS (
				SELECT 1 FROM product_category_assignments a JOIN category_tree c ON c.id=a.category_id
				WHERE a.product_id=p.id
			))
		ORDER BY p.created_at DESC,p.id DESC LIMIT $1`
	rows, err := db.QueryContext(r.Context(), query, limit, categoryID, specialOnly)
	if err != nil {
		fail(w, err)
		return
	}
	defer rows.Close()
	items := make([]newProduct, 0, limit)
	for rows.Next() {
		var item newProduct
		if err := rows.Scan(&item.ID, &item.Name, &item.Slug, &item.Image, &item.Price, &item.FinalPrice); err != nil {
			fail(w, err)
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	respond(w, http.StatusOK, map[string]any{"products": items})
}
