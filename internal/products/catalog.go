package products

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/lib/pq"
)

func publicCatalog(w http.ResponseWriter, r *http.Request, db *sql.DB) {
	params := r.URL.Query()
	offset := 0
	if params.Has("offset") {
		value, err := strconv.Atoi(params.Get("offset"))
		if err != nil || value < 0 {
			respond(w, http.StatusBadRequest, map[string]string{"error": "invalid_offset"})
			return
		}
		offset = value
	}
	var maxPrice *int64
	if params.Has("max_price") {
		value, err := strconv.ParseInt(params.Get("max_price"), 10, 64)
		if err != nil || value < 0 {
			respond(w, http.StatusBadRequest, map[string]string{"error": "invalid_max_price"})
			return
		}
		maxPrice = &value
	}
	const query = `
		WITH RECURSIVE category_paths(id, ancestor_id) AS (
			SELECT id,id FROM product_categories
			UNION
			SELECT path.id,c.parent_id FROM category_paths path
			JOIN product_categories c ON c.id=path.ancestor_id WHERE c.parent_id IS NOT NULL
		), cards AS (
			SELECT p.id,p.name,p.slug,p.code,p.is_special_offer AS "isSpecialOffer",p.created_at,
				COALESCE(b.slug,'') AS "brandSlug",COALESCE(b.name_fa,'') AS brand,
				` + productThumbnail + ` AS image,
				v.price_amount AS "compareAtPrice",COALESCE(v.final_price,0) AS price,
				EXISTS (SELECT 1 FROM product_variants WHERE product_id=p.id AND is_active AND stock_quantity>0) AS "inStock",
				ARRAY(SELECT DISTINCT c.slug FROM product_category_assignments a
					JOIN category_paths path ON path.id=a.category_id
					JOIN product_categories c ON c.id=path.ancestor_id WHERE a.product_id=p.id) AS "categorySlugs",
				COALESCE((SELECT jsonb_agg(DISTINCT jsonb_build_object('name',a.name,'value',av.value->>'value','color',av.value->>'color'))
					FROM product_variants variant JOIN product_variant_values vv ON vv.variant_id=variant.id
					JOIN product_attributes a ON a.id=vv.attribute_id JOIN product_attribute_values av ON av.id=vv.attribute_value_id
					WHERE variant.product_id=p.id AND variant.is_active),'[]'::jsonb) AS options
			FROM products p LEFT JOIN brands b ON b.id=p.brand_id AND b.status='active'
			` + productListPricing + `
			WHERE p.status='published' AND p.deleted_at IS NULL AND ($12='' OR p.slug=$12)
		), scoped AS (
			SELECT * FROM cards WHERE ($2='' OR $2=ANY("categorySlugs")) AND ($3='' OR "brandSlug"=$3)
				AND ($4='' OR strpos(lower(name||' '||brand||' '||code),lower($4))>0 OR EXISTS (
					SELECT 1 FROM product_categories WHERE slug=ANY(cards."categorySlugs") AND strpos(lower(name),lower($4))>0
				))
		), filtered AS (
			SELECT * FROM scoped
			WHERE (cardinality($5::text[])=0 OR "categorySlugs"::text[] && $5::text[])
				AND (cardinality($6::text[])=0 OR "brandSlug"=ANY($6::text[]))
				AND ($7::bigint IS NULL OR price<=$7)
				AND (NOT $8 OR "inStock")
				AND (cardinality($9::text[])=0 OR EXISTS (SELECT 1 FROM jsonb_array_elements(options) AS opt
					WHERE opt->>'value'=ANY($9::text[]) AND (NULLIF(opt->>'color','') IS NOT NULL OR lower(trim(opt->>'name')) IN ('رنگ','color','colour'))))
				AND (cardinality($10::text[])=0 OR EXISTS (SELECT 1 FROM jsonb_array_elements(options) AS opt
					WHERE opt->>'value'=ANY($10::text[]) AND NULLIF(opt->>'color','') IS NULL AND lower(trim(opt->>'name')) NOT IN ('رنگ','color','colour')))
		), page AS (
			SELECT *, row_number() OVER (ORDER BY
				CASE WHEN $11='cheap' THEN price END ASC,
				CASE WHEN $11='expensive' THEN price END DESC,
				created_at DESC,id DESC) AS position
			FROM filtered ORDER BY position LIMIT 12 OFFSET $1
		)
		SELECT
			COALESCE((SELECT jsonb_agg(to_jsonb(page)-'created_at'-'position' ORDER BY position) FROM page),'[]'::jsonb),
			(SELECT count(*) FROM filtered),
			COALESCE((SELECT jsonb_agg(DISTINCT option) FROM scoped CROSS JOIN LATERAL jsonb_array_elements(options) AS option),'[]'::jsonb),
			COALESCE((SELECT jsonb_agg(jsonb_build_object('id',id,'parentId',parent_id,'name',name,'slug',slug) ORDER BY id)
				FROM product_categories),'[]'::jsonb),
			COALESCE((SELECT jsonb_agg(jsonb_build_object('name',name_fa,'slug',slug) ORDER BY name_fa,id)
				FROM brands WHERE status='active'),'[]'::jsonb)`
	var products, categories, brands, options json.RawMessage
	var total int64
	if err := db.QueryRowContext(r.Context(), query, offset, params.Get("category"), params.Get("brand"), strings.TrimSpace(params.Get("q")),
		pq.Array(append([]string{}, params["categories"]...)), pq.Array(append([]string{}, params["brands"]...)), maxPrice, params.Get("in_stock") == "1",
		pq.Array(append([]string{}, params["colors"]...)), pq.Array(append([]string{}, params["sizes"]...)), params.Get("sort"), params.Get("slug")).
		Scan(&products, &total, &options, &categories, &brands); err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	respond(w, http.StatusOK, map[string]any{"products": products, "categories": categories, "brands": brands, "options": options, "total": total})
}
