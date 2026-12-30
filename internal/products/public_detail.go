package products

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
)

func publicProduct(w http.ResponseWriter, r *http.Request, db *sql.DB) {
	var id int64
	var slug, name, code, description, brand string
	var special bool
	var images, variants, guide, related json.RawMessage
	err := db.QueryRowContext(r.Context(), `
		SELECT p.id, p.slug, p.name, p.code, COALESCE(p.description,''), COALESCE(b.name_fa,''), p.is_special_offer, COALESCE(p.size_guide,'null'::jsonb),
			COALESCE((SELECT jsonb_agg(CASE WHEN starts_with(i.image_path,'data:')
				THEN '/api/product-images/' || i.id::text ELSE i.image_path END
				ORDER BY (i.variant_id IS NOT NULL), i.sort_order, i.id)
				FROM product_images i WHERE i.product_id=p.id),'[]'::jsonb),
			COALESCE((SELECT jsonb_agg(jsonb_build_object(
				'id', v.id, 'sku', COALESCE(v.sku,''), 'stock', v.stock_quantity, 'price', v.price_amount,
				'finalPrice', CASE WHEN p.discount_type=0 THEN GREATEST(0, priced.base-p.discount_value)
					ELSE priced.base-floor(priced.base::numeric*p.discount_value/100)::bigint END,
				'image', (SELECT CASE WHEN starts_with(i.image_path,'data:')
					THEN '/api/product-images/' || i.id::text ELSE i.image_path END
					FROM product_images i WHERE i.product_id=p.id AND i.variant_id=v.id ORDER BY i.sort_order,i.id LIMIT 1),
				'options', COALESCE((SELECT jsonb_agg(jsonb_build_object('name',a.name,'value',av.value->>'value','color',av.value->>'color')
					ORDER BY a.sort_order,a.id)
					FROM product_variant_values vv JOIN product_attributes a ON a.id=vv.attribute_id
					JOIN product_attribute_values av ON av.id=vv.attribute_value_id WHERE vv.variant_id=v.id),'[]'::jsonb)
			) ORDER BY v.id) FROM product_variants v
			CROSS JOIN LATERAL (SELECT COALESCE(p.sale_price_amount,v.sale_price_amount,v.price_amount) AS base) priced
			WHERE v.product_id=p.id AND v.is_active),'[]'::jsonb),
			COALESCE((SELECT jsonb_agg(card.item ORDER BY requested.position)
				FROM jsonb_array_elements(p.related_product_ids) WITH ORDINALITY AS requested(value, position)
				CROSS JOIN LATERAL (
					SELECT jsonb_build_object(
						'id', p.id::text, 'slug', p.slug, 'name', p.name, 'brand', COALESCE(b.name_fa,''),
						'price', COALESCE(v.final_price,0), 'compareAtPrice', v.price_amount,
						'image', `+productThumbnail+`,
						'inStock', EXISTS (SELECT 1 FROM product_variants WHERE product_id=p.id AND is_active AND stock_quantity>0)
					) AS item
					FROM products p LEFT JOIN brands b ON b.id=p.brand_id AND b.status='active'
					`+productListPricing+`
					WHERE to_jsonb(p.id)=requested.value AND p.status='published' AND p.deleted_at IS NULL
				) card
				WHERE requested.value <> to_jsonb(p.id)),'[]'::jsonb)
		FROM products p LEFT JOIN brands b ON b.id=p.brand_id
		WHERE p.slug=$1 AND p.status='published' AND p.deleted_at IS NULL`, r.PathValue("slug")).
		Scan(&id, &slug, &name, &code, &description, &brand, &special, &guide, &images, &variants, &related)
	if errors.Is(err, sql.ErrNoRows) {
		respond(w, http.StatusNotFound, map[string]string{"error": "product_not_found"})
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	respond(w, http.StatusOK, map[string]any{
		"id": id, "slug": slug, "name": name, "code": code, "description": description,
		"brand": brand, "isSpecialOffer": special, "size_guide": guide, "images": images, "variants": variants, "relatedProducts": related,
	})
}
