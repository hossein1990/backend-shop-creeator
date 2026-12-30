package products

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/lib/pq"
)

type productEdit struct {
	SizeGuide         json.RawMessage      `json:"size_guide,omitempty"`
	SpecialOffer      *bool                `json:"is_special_offer,omitempty"`
	Images            *[]productImageInput `json:"images,omitempty"`
	Code              *string              `json:"code,omitempty"`
	DiscountValue     *int64               `json:"discount_value,omitempty"`
	DiscountType      *int16               `json:"discount_type,omitempty"`
	Name              string               `json:"name"`
	Slug              string               `json:"slug"`
	Description       string               `json:"description"`
	Status            string               `json:"status"`
	Sale              *int64               `json:"sale_price_amount"`
	Variants          []variantEdit        `json:"variants"`
	DeletedVariantIDs []int64              `json:"deleted_variant_ids,omitempty"`
	Brand             json.RawMessage      `json:"brand_id,omitempty"`
	Categories        *[]int64             `json:"category_ids,omitempty"`
	Related           *[]int64             `json:"related_product_ids,omitempty"`
}

type variantEdit struct {
	ID       int64    `json:"id"`
	SKU      string   `json:"sku"`
	Price    *int64   `json:"price_amount"`
	Sale     *int64   `json:"sale_price_amount"`
	Stock    int32    `json:"stock_quantity"`
	Label    string   `json:"label,omitempty"`
	ValueIDs *[]int64 `json:"value_ids,omitempty"`
}

func deleteVariant(w http.ResponseWriter, r *http.Request, db *sql.DB) {
	id, idErr := strconv.ParseInt(r.PathValue("id"), 10, 64)
	variantID, variantErr := strconv.ParseInt(r.PathValue("variantID"), 10, 64)
	if idErr != nil || variantErr != nil || id < 1 || variantID < 1 {
		respond(w, http.StatusBadRequest, map[string]string{"error": "invalid_id"})
		return
	}
	ctx := r.Context()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		fail(w, err)
		return
	}
	defer tx.Rollback()
	var locked int64
	err = tx.QueryRowContext(ctx, `SELECT id FROM products WHERE id=$1 AND deleted_at IS NULL FOR UPDATE`, id).Scan(&locked)
	if err == nil {
		err = tx.QueryRowContext(ctx, `DELETE FROM product_variants WHERE product_id=$1 AND id=$2 RETURNING id`, id, variantID).Scan(&locked)
	}
	if errors.Is(err, sql.ErrNoRows) {
		respond(w, http.StatusNotFound, map[string]string{"error": "variant_not_found"})
		return
	}
	if err != nil {
		writeCreateError(w, err)
		return
	}
	_, err = tx.ExecContext(ctx, `UPDATE products p SET updated_at=now(),
		attribute_id=(SELECT string_agg(a.attribute_id::text, ',' ORDER BY a.attribute_id)
			FROM (SELECT DISTINCT vv.attribute_id FROM product_variant_values vv
			JOIN product_variants v ON v.id=vv.variant_id WHERE v.product_id=p.id) a)
		WHERE p.id=$1`, id)
	if err != nil {
		fail(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		writeCreateError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func editProduct(w http.ResponseWriter, r *http.Request, db *sql.DB) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		respond(w, http.StatusBadRequest, map[string]string{"error": "invalid_id"})
		return
	}
	ctx := r.Context()
	var product productEdit
	var images []byte
	if r.Method == http.MethodGet {
		var variants, brand, categories, related []byte
		err = db.QueryRowContext(ctx, `SELECT p.name,p.slug,p.description,p.status,p.sale_price_amount,p.code,p.discount_value,p.discount_type,p.is_special_offer,COALESCE(p.size_guide,'null'::jsonb),
			COALESCE(to_jsonb(p.brand_id),'null'::jsonb), COALESCE((SELECT jsonb_agg(category_id ORDER BY category_id)
				FROM product_category_assignments WHERE product_id=p.id),'[]'::jsonb),
			COALESCE((SELECT jsonb_agg(related.id ORDER BY requested.position)
				FROM jsonb_array_elements(p.related_product_ids) WITH ORDINALITY AS requested(value,position)
				JOIN products related ON to_jsonb(related.id)=requested.value AND related.deleted_at IS NULL),'[]'::jsonb),
			COALESCE((SELECT jsonb_agg(jsonb_build_object(
				'id', v.id, 'sku', COALESCE(v.sku,''), 'price_amount', v.price_amount,
				'sale_price_amount', v.sale_price_amount, 'stock_quantity', v.stock_quantity,
				'value_ids', COALESCE((SELECT jsonb_agg(attribute_value_id ORDER BY attribute_id)
					FROM product_variant_values WHERE variant_id=v.id),'[]'::jsonb), 'label',
				COALESCE((SELECT string_agg(a.name || ': ' || (av.value->>'value'), ' / ' ORDER BY a.sort_order,a.id)
					FROM product_variant_values vv JOIN product_attributes a ON a.id=vv.attribute_id
					JOIN product_attribute_values av ON av.id=vv.attribute_value_id WHERE vv.variant_id=v.id),'')
			) ORDER BY v.id) FROM product_variants v WHERE v.product_id=p.id),'[]'::jsonb)
			,COALESCE((SELECT jsonb_agg(jsonb_build_object('id',i.id,'slot',i.sort_order,'variant_key',v.combination_key,
				'url',CASE WHEN starts_with(i.image_path,'data:') THEN '/api/product-images/' || i.id::text ELSE i.image_path END)
				ORDER BY i.sort_order,i.id) FROM product_images i LEFT JOIN product_variants v ON v.id=i.variant_id
				WHERE i.product_id=p.id),'[]'::jsonb)
			FROM products p WHERE p.id=$1 AND p.deleted_at IS NULL`, id).
			Scan(&product.Name, &product.Slug, &product.Description, &product.Status, &product.Sale,
				&product.Code, &product.DiscountValue, &product.DiscountType, &product.SpecialOffer, &product.SizeGuide, &brand, &categories, &related, &variants, &images)
		product.Brand = brand
		if err == nil {
			err = json.Unmarshal(variants, &product.Variants)
		}
		if err == nil {
			err = json.Unmarshal(categories, &product.Categories)
		}
		if err == nil {
			err = json.Unmarshal(related, &product.Related)
		}
	} else {
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, productBodyLimit))
		decoder.DisallowUnknownFields()
		if decoder.Decode(&product) != nil || !errors.Is(decoder.Decode(new(json.RawMessage)), io.EOF) {
			respond(w, http.StatusBadRequest, map[string]string{"error": "invalid_product"})
			return
		}
		if product.SizeGuide != nil {
			var guide *sizeGuide
			decoder := json.NewDecoder(bytes.NewReader(product.SizeGuide))
			decoder.DisallowUnknownFields()
			if decoder.Decode(&guide) != nil {
				respond(w, http.StatusBadRequest, map[string]string{"error": "invalid_size_guide"})
				return
			}
			product.SizeGuide, err = normalizeSizeGuide(guide)
			if err != nil {
				respond(w, http.StatusBadRequest, map[string]string{"error": "invalid_size_guide"})
				return
			}
		}
		product.Name = strings.TrimSpace(product.Name)
		product.Slug = strings.ToLower(strings.TrimSpace(product.Slug))
		if product.Code != nil {
			*product.Code = strings.TrimSpace(*product.Code)
		}
		if (product.Code != nil && !validProductCode(*product.Code)) ||
			((product.DiscountValue == nil) != (product.DiscountType == nil)) ||
			(product.DiscountValue != nil && !validDiscount(*product.DiscountValue, *product.DiscountType)) {
			respond(w, http.StatusBadRequest, map[string]string{"error": "invalid_code_or_discount"})
			return
		}
		if product.Name == "" || utf8.RuneCountInString(product.Name) > 200 ||
			utf8.RuneCountInString(product.Slug) > 200 || !productSlug.MatchString(product.Slug) ||
			(product.Status != "draft" && product.Status != "published") || (product.Sale != nil && *product.Sale < 0) {
			respond(w, http.StatusBadRequest, map[string]string{"error": "invalid_product"})
			return
		}
		saveProductEdit(w, r, db, id, product)
		return
	}
	if errors.Is(err, sql.ErrNoRows) {
		respond(w, http.StatusNotFound, map[string]string{"error": "product_not_found"})
		return
	}
	if err != nil {
		writeCreateError(w, err)
		return
	}
	respond(w, http.StatusOK, struct {
		productEdit
		Images json.RawMessage `json:"images"`
	}{productEdit: product, Images: images})
}

func saveProductEdit(w http.ResponseWriter, r *http.Request, db *sql.DB, id int64, product productEdit) {
	ctx := r.Context()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		fail(w, err)
		return
	}
	defer tx.Rollback()
	var lockedID int64
	err = tx.QueryRowContext(ctx, `SELECT id FROM products WHERE id=$1 AND deleted_at IS NULL FOR UPDATE`, id).Scan(&lockedID)
	if errors.Is(err, sql.ErrNoRows) {
		respond(w, http.StatusNotFound, map[string]string{"error": "product_not_found"})
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	seen := map[int64]bool{}
	if product.Brand != nil {
		var brand *int64
		if json.Unmarshal(product.Brand, &brand) != nil || (brand != nil && *brand < 1) {
			respond(w, http.StatusBadRequest, map[string]string{"error": "invalid_reference"})
			return
		}
		if _, err = tx.ExecContext(ctx, `UPDATE products SET brand_id=$2 WHERE id=$1`, id, brand); err != nil {
			writeCreateError(w, err)
			return
		}
	}
	if product.Categories != nil {
		if len(*product.Categories) > 100 {
			respond(w, http.StatusBadRequest, map[string]string{"error": "invalid_reference"})
			return
		}
		if _, err = tx.ExecContext(ctx, `DELETE FROM product_category_assignments WHERE product_id=$1`, id); err != nil {
			fail(w, err)
			return
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO product_category_assignments (product_id,category_id)
			SELECT $1,category FROM unnest($2::bigint[]) AS category ON CONFLICT DO NOTHING`, id, pq.Array(*product.Categories)); err != nil {
			writeCreateError(w, err)
			return
		}
	}
	if product.Related != nil {
		var count int
		err = tx.QueryRowContext(ctx, `SELECT count(*) FROM products WHERE deleted_at IS NULL AND id <> $1 AND id=ANY($2)`, id, pq.Array(*product.Related)).Scan(&count)
		if err != nil {
			fail(w, err)
			return
		}
		if count != len(*product.Related) || count > 100 {
			respond(w, http.StatusBadRequest, map[string]string{"error": "invalid_related_products"})
			return
		}
		encoded, err := json.Marshal(product.Related)
		if err != nil {
			fail(w, err)
			return
		}
		if _, err = tx.ExecContext(ctx, `UPDATE products SET related_product_ids=$2::jsonb WHERE id=$1`, id, string(encoded)); err != nil {
			writeCreateError(w, err)
			return
		}
	}
	if len(product.DeletedVariantIDs) > 200 {
		respond(w, http.StatusBadRequest, map[string]string{"error": "invalid_variant"})
		return
	}
	for _, variantID := range product.DeletedVariantIDs {
		var removed int64
		err = tx.QueryRowContext(ctx, `DELETE FROM product_variants WHERE product_id=$1 AND id=$2 RETURNING id`, id, variantID).Scan(&removed)
		if err != nil {
			writeCreateError(w, err)
			return
		}
	}
	for _, variant := range product.Variants {
		if variant.ID == 0 || variant.ValueIDs == nil {
			continue
		}
		// Move edited keys aside so two variants can exchange combinations.
		_, err = tx.ExecContext(ctx, `UPDATE product_variants SET combination_key='edit:' || id::text WHERE product_id=$1 AND id=$2`, id, variant.ID)
		if err != nil {
			writeCreateError(w, err)
			return
		}
	}
	for _, variant := range product.Variants {
		sale := variant.Sale
		if sale == nil {
			sale = product.Sale
		}
		variant.SKU = strings.TrimSpace(variant.SKU)
		if variant.ID < 0 || (variant.ID == 0 && (variant.ValueIDs == nil || len(*variant.ValueIDs) == 0)) ||
			seen[variant.ID] || len(product.Variants) > 200 ||
			variant.Price == nil || *variant.Price < 0 || variant.Stock < 0 || utf8.RuneCountInString(variant.SKU) > 120 ||
			(sale != nil && (*sale < 0 || *sale >= *variant.Price)) {
			respond(w, http.StatusBadRequest, map[string]string{"error": "invalid_variant"})
			return
		}
		var updated int64
		if variant.ID == 0 {
			values := *variant.ValueIDs
			slices.Sort(values)
			parts := make([]string, 0, len(values))
			for _, valueID := range values {
				parts = append(parts, strconv.FormatInt(valueID, 10))
			}
			err = tx.QueryRowContext(ctx, `INSERT INTO product_variants
				(product_id,sku,price_amount,sale_price_amount,stock_quantity,combination_key)
				VALUES ($1,NULLIF($2,''),$3,$4,$5,$6) RETURNING id`,
				id, variant.SKU, variant.Price, variant.Sale, variant.Stock, strings.Join(parts, ",")).Scan(&updated)
		} else {
			seen[variant.ID] = true
			err = tx.QueryRowContext(ctx, `UPDATE product_variants SET sku=NULLIF($3,''),price_amount=$4,sale_price_amount=$5,stock_quantity=$6
				WHERE id=$2 AND product_id=$1 RETURNING id`, id, variant.ID, variant.SKU, variant.Price, variant.Sale, variant.Stock).Scan(&updated)
		}
		if err != nil {
			writeCreateError(w, err)
			return
		}
		if variant.ValueIDs != nil {
			values := *variant.ValueIDs
			if len(values) > 30 || (len(values) == 0 && len(product.Variants) > 1) {
				respond(w, http.StatusBadRequest, map[string]string{"error": "invalid_variant"})
				return
			}
			slices.Sort(values)
			parts := make([]string, 0, len(values))
			if _, err = tx.ExecContext(ctx, `DELETE FROM product_variant_values WHERE variant_id=$1`, updated); err != nil {
				writeCreateError(w, err)
				return
			}
			for _, valueID := range values {
				var attributeID int64
				err = tx.QueryRowContext(ctx, `INSERT INTO product_variant_values
					SELECT $1,attribute_id,id FROM product_attribute_values WHERE id=$2 RETURNING attribute_id`, updated, valueID).Scan(&attributeID)
				if err != nil {
					writeCreateError(w, err)
					return
				}
				parts = append(parts, strconv.FormatInt(valueID, 10))
			}
			_, err = tx.ExecContext(ctx, `UPDATE product_variants SET combination_key=$2 WHERE id=$1`, updated, strings.Join(parts, ","))
			if err != nil {
				writeCreateError(w, err)
				return
			}
		}
	}
	if len(product.DeletedVariantIDs) > 0 {
		var remaining int
		err = tx.QueryRowContext(ctx, `SELECT count(*) FROM product_variants WHERE product_id=$1`, id).Scan(&remaining)
		if err != nil {
			fail(w, err)
			return
		}
		if remaining == 0 {
			respond(w, http.StatusBadRequest, map[string]string{"error": "last_variant"})
			return
		}
	}
	var updated int64
	var guide *string
	if product.SizeGuide != nil {
		encoded := string(product.SizeGuide)
		guide = &encoded
	}
	err = tx.QueryRowContext(ctx, `UPDATE products p SET name=$2,slug=$3,description=$4,status=$5,sale_price_amount=$6,updated_at=now(),
		code=COALESCE($7,p.code),discount_value=COALESCE($8,p.discount_value),discount_type=COALESCE($9,p.discount_type),
		is_special_offer=COALESCE($10,p.is_special_offer), size_guide=NULLIF(COALESCE($11::jsonb,p.size_guide),'null'::jsonb),
		attribute_id=(SELECT string_agg(a.attribute_id::text, ',' ORDER BY a.attribute_id)
			FROM (SELECT DISTINCT vv.attribute_id FROM product_variant_values vv
			JOIN product_variants v ON v.id=vv.variant_id WHERE v.product_id=p.id) a)
		WHERE p.id=$1 AND NOT EXISTS (SELECT 1 FROM product_variants v
			WHERE v.product_id=p.id AND v.sale_price_amount IS NULL AND v.price_amount <= $6::bigint)
		RETURNING p.id`, id, product.Name, product.Slug, product.Description, product.Status, product.Sale,
		product.Code, product.DiscountValue, product.DiscountType, product.SpecialOffer, guide).Scan(&updated)
	if errors.Is(err, sql.ErrNoRows) {
		respond(w, http.StatusBadRequest, map[string]string{"error": "invalid_sale_price"})
		return
	}
	if err != nil {
		writeCreateError(w, err)
		return
	}
	if product.Images != nil {
		if err = saveProductImages(ctx, tx, id, id, *product.Images); err != nil {
			imageError(w, err)
			return
		}
	} else {
		var featured bool
		err = tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM product_images WHERE product_id=$1 AND sort_order=0 AND variant_id IS NULL)`, id).Scan(&featured)
		if err != nil {
			fail(w, err)
			return
		}
		if !featured {
			imageError(w, errFeaturedRequired)
			return
		}
	}
	if err = tx.Commit(); err != nil {
		writeCreateError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
