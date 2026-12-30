package products

import (
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"strings"
)

type listItem struct {
	Code       string          `json:"code"`
	ID         int64           `json:"id"`
	Name       string          `json:"name"`
	Slug       string          `json:"slug"`
	Status     string          `json:"status"`
	Brand      *string         `json:"brand"`
	Categories json.RawMessage `json:"categories"`
	Price      *int64          `json:"price_amount"`
	SalePrice  *int64          `json:"sale_price_amount"`
	PublicSale *int64          `json:"public_sale_price_amount"`
	Discount   *int64          `json:"discount_amount"`
	FinalPrice *int64          `json:"final_price_amount"`
	Stock      int64           `json:"stock_quantity"`
	Image      *string         `json:"image"`
}

func RegisterRoutes(mux *http.ServeMux, db *sql.DB, requireAdmin func(http.HandlerFunc) http.HandlerFunc) {
	mux.HandleFunc("GET /api/catalog", func(w http.ResponseWriter, r *http.Request) {
		publicCatalog(w, r, db)
	})
	mux.HandleFunc("GET /api/products/{slug}", func(w http.ResponseWriter, r *http.Request) {
		publicProduct(w, r, db)
	})
	mux.HandleFunc("GET /api/products/new", func(w http.ResponseWriter, r *http.Request) {
		listNewProducts(w, r, db)
	})
	mux.HandleFunc("GET /api/products/special-offers", func(w http.ResponseWriter, r *http.Request) {
		listPublicProductCards(w, r, db, nil, true)
	})
	mux.HandleFunc("GET /api/categories/{id}/products", func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id < 1 {
			respond(w, http.StatusBadRequest, map[string]string{"error": "invalid_category_id"})
			return
		}
		listPublicProductCards(w, r, db, &id, false)
	})
	mux.HandleFunc("GET /api/product-images/{id}", func(w http.ResponseWriter, r *http.Request) {
		serveProductImage(w, r, db)
	})
	mux.HandleFunc("DELETE /api/admin/products/{id}", requireAdmin(func(w http.ResponseWriter, r *http.Request) {
		deleteProduct(w, r, db)
	}))
	mux.HandleFunc("DELETE /api/admin/products/{id}/variants/{variantID}", requireAdmin(func(w http.ResponseWriter, r *http.Request) {
		deleteVariant(w, r, db)
	}))
	mux.HandleFunc("GET /api/admin/products/{id}", requireAdmin(func(w http.ResponseWriter, r *http.Request) {
		editProduct(w, r, db)
	}))
	mux.HandleFunc("PUT /api/admin/products/{id}", requireAdmin(func(w http.ResponseWriter, r *http.Request) {
		editProduct(w, r, db)
	}))
	mux.HandleFunc("PATCH /api/admin/products/status", requireAdmin(func(w http.ResponseWriter, r *http.Request) {
		bulkStatus(w, r, db)
	}))
	mux.HandleFunc("POST /api/admin/products", requireAdmin(func(w http.ResponseWriter, r *http.Request) {
		create(w, r, db)
	}))
	mux.HandleFunc("GET /api/admin/products", requireAdmin(func(w http.ResponseWriter, r *http.Request) {
		list(w, r, db)
	}))
}

const productThumbnail = `(SELECT CASE WHEN starts_with(image_path,'data:') THEN '/api/product-images/' || id::text ELSE image_path END
	FROM product_images WHERE product_id = p.id
	ORDER BY (variant_id IS NOT NULL), sort_order, id LIMIT 1)`

const productListPricing = `LEFT JOIN LATERAL (
	SELECT price_amount, discount_base,
		CASE WHEN p.discount_type=0 THEN GREATEST(0, discount_base-p.discount_value)
			ELSE discount_base-floor(discount_base::numeric*p.discount_value/100)::bigint END AS final_price
	FROM (SELECT price_amount, id, COALESCE(p.sale_price_amount, sale_price_amount, price_amount) AS discount_base
		FROM product_variants WHERE product_id = p.id AND is_active) priced
	ORDER BY final_price, id LIMIT 1
) v ON true`

func list(w http.ResponseWriter, r *http.Request, db *sql.DB) {
	const limit = 20
	offset := 0
	if raw := r.URL.Query().Get("offset"); raw != "" {
		value, err := strconv.ParseInt(raw, 10, 32)
		if err != nil || value < 0 {
			respond(w, http.StatusBadRequest, map[string]string{"error": "invalid_offset"})
			return
		}
		offset = int(value)
	}
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	const statement = `
		SELECT p.id, p.name, p.slug, p.status, b.name_fa, p.code,
			COALESCE((SELECT jsonb_agg(c.name ORDER BY c.name, c.id)
				FROM product_category_assignments a JOIN product_categories c ON c.id = a.category_id
				WHERE a.product_id = p.id), '[]'::jsonb),
			v.price_amount, NULLIF(v.final_price, v.price_amount), p.sale_price_amount,
			v.discount_base - v.final_price, v.final_price,
			COALESCE((SELECT sum(stock_quantity) FROM product_variants WHERE product_id = p.id AND is_active), 0),
			` + productThumbnail + `
		FROM products p
		LEFT JOIN brands b ON b.id = p.brand_id
		` + productListPricing + `
		WHERE p.deleted_at IS NULL AND ($1 = '' OR strpos(lower(p.name), lower($1)) > 0 OR strpos(lower(p.slug), lower($1)) > 0
			OR strpos(lower(p.code), lower($1)) > 0
			OR EXISTS (SELECT 1 FROM product_variants s WHERE s.product_id = p.id AND strpos(lower(s.sku), lower($1)) > 0))
		ORDER BY p.id DESC LIMIT $2 OFFSET $3`
	rows, err := db.QueryContext(r.Context(), statement, query, limit+1, offset)
	if err != nil {
		fail(w, err)
		return
	}
	defer rows.Close()
	items := make([]listItem, 0, limit+1)
	for rows.Next() {
		var item listItem
		if err := rows.Scan(&item.ID, &item.Name, &item.Slug, &item.Status, &item.Brand, &item.Code, &item.Categories,
			&item.Price, &item.SalePrice, &item.PublicSale, &item.Discount, &item.FinalPrice, &item.Stock, &item.Image); err != nil {
			fail(w, err)
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		fail(w, err)
		return
	}
	hasMore := len(items) > limit
	if hasMore {
		items = items[:limit]
	}
	respond(w, http.StatusOK, map[string]any{"products": items, "has_more": hasMore, "limit": limit})
}

func fail(w http.ResponseWriter, err error) {
	log.Printf("list products: %v", err)
	respond(w, http.StatusInternalServerError, map[string]string{"error": "internal_error"})
}

func respond(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
