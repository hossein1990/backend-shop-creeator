package products

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/lib/pq"
)

type variantInput struct {
	SKU    string  `json:"sku"`
	Price  *int64  `json:"price_amount"`
	Sale   *int64  `json:"sale_price_amount"`
	Stock  int32   `json:"stock_quantity"`
	Values []int64 `json:"value_ids"`
}

type productInput struct {
	SizeGuide     *sizeGuide          `json:"size_guide"`
	SpecialOffer  bool                `json:"is_special_offer"`
	Images        []productImageInput `json:"images"`
	CopySource    *int64              `json:"copy_source_id"`
	Code          string              `json:"code"`
	DiscountValue int64               `json:"discount_value"`
	DiscountType  int16               `json:"discount_type"`
	Name          string              `json:"name"`
	Slug          string              `json:"slug"`
	Description   string              `json:"description"`
	Status        string              `json:"status"`
	Brand         *int64              `json:"brand_id"`
	Sale          *int64              `json:"sale_price_amount"`
	Categories    []int64             `json:"category_ids"`
	Related       []int64             `json:"related_product_ids"`
	Variants      []variantInput      `json:"variants"`
}

var productSlug = regexp.MustCompile(`^[\pL\pM\pN]+(?:-[\pL\pM\pN]+)*$`)

func validDiscount(value int64, kind int16) bool {
	return value >= 0 && (kind == 0 || (kind == 1 && value <= 100))
}

func validProductCode(code string) bool {
	return code != "" && utf8.RuneCountInString(code) <= 120 && !strings.ContainsRune(code, 0)
}

func create(w http.ResponseWriter, r *http.Request, db *sql.DB) {
	invalid := func(code string) { respond(w, http.StatusBadRequest, map[string]string{"error": code}) }
	var input productInput
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, productBodyLimit))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil || !errors.Is(decoder.Decode(new(json.RawMessage)), io.EOF) {
		invalid("invalid_json")
		return
	}
	input.Name = strings.TrimSpace(input.Name)
	input.Slug = strings.ToLower(strings.TrimSpace(input.Slug))
	input.Code = strings.TrimSpace(input.Code)
	if !validProductCode(input.Code) || !validDiscount(input.DiscountValue, input.DiscountType) {
		invalid("invalid_code_or_discount")
		return
	}
	if input.Name == "" || utf8.RuneCountInString(input.Name) > 200 ||
		utf8.RuneCountInString(input.Slug) > 200 || !productSlug.MatchString(input.Slug) ||
		(input.Status != "draft" && input.Status != "published") || (input.Sale != nil && *input.Sale < 0) ||
		len(input.Variants) == 0 || len(input.Variants) > 200 || len(input.Categories) > 100 {
		invalid("invalid_product")
		return
	}
	guide, err := normalizeSizeGuide(input.SizeGuide)
	if err != nil {
		invalid("invalid_size_guide")
		return
	}
	ctx := r.Context()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		fail(w, err)
		return
	}
	defer tx.Rollback()
	if input.CopySource != nil {
		var sourceID int64
		err = tx.QueryRowContext(ctx, `SELECT id FROM products WHERE id=$1 AND deleted_at IS NULL FOR SHARE`, input.CopySource).Scan(&sourceID)
		if err != nil {
			writeCreateError(w, err)
			return
		}
	}
	if input.Related == nil {
		input.Related = []int64{}
	}
	var relatedCount int
	if err = tx.QueryRowContext(ctx, `SELECT count(*) FROM products WHERE deleted_at IS NULL AND id = ANY($1)`, pq.Array(input.Related)).Scan(&relatedCount); err != nil {
		fail(w, err)
		return
	}
	if relatedCount != len(input.Related) || relatedCount > 100 {
		invalid("invalid_related_products")
		return
	}
	related, err := json.Marshal(input.Related)
	if err != nil {
		fail(w, err)
		return
	}
	var id int64
	err = tx.QueryRowContext(ctx, `INSERT INTO products (name,slug,description,status,brand_id,sale_price_amount,related_product_ids,code,discount_value,discount_type,is_special_offer,size_guide)
		VALUES ($1,$2,$3,$4,$5,$6,$7::jsonb,$8,$9,$10,$11,NULLIF($12::jsonb,'null'::jsonb)) RETURNING id`, input.Name, input.Slug, input.Description, input.Status, input.Brand, input.Sale, string(related),
		input.Code, input.DiscountValue, input.DiscountType, input.SpecialOffer, string(guide)).Scan(&id)
	if err != nil {
		writeCreateError(w, err)
		return
	}
	for _, category := range input.Categories {
		_, err = tx.ExecContext(ctx, `INSERT INTO product_category_assignments VALUES ($1,$2) ON CONFLICT DO NOTHING`, id, category)
		if err != nil {
			writeCreateError(w, err)
			return
		}
	}
	attributes := map[int64]bool{}
	for _, variant := range input.Variants {
		sale := variant.Sale
		if sale == nil {
			sale = input.Sale
		}
		if variant.Price == nil || *variant.Price < 0 || variant.Stock < 0 ||
			(sale != nil && (*sale < 0 || *sale >= *variant.Price)) ||
			utf8.RuneCountInString(variant.SKU) > 120 || len(variant.Values) > 30 ||
			(len(input.Variants) > 1 && len(variant.Values) == 0) {
			invalid("invalid_variant")
			return
		}
		parts := make([]string, 0, len(variant.Values))
		slices.Sort(variant.Values)
		for _, valueID := range variant.Values {
			parts = append(parts, strconv.FormatInt(valueID, 10))
		}
		var variantID int64
		err = tx.QueryRowContext(ctx, `INSERT INTO product_variants (product_id,sku,price_amount,sale_price_amount,stock_quantity,combination_key)
			VALUES ($1,NULLIF($2,''),$3,$4,$5,$6) RETURNING id`, id, strings.TrimSpace(variant.SKU),
			variant.Price, variant.Sale, variant.Stock, strings.Join(parts, ",")).Scan(&variantID)
		if err != nil {
			writeCreateError(w, err)
			return
		}
		for _, valueID := range variant.Values {
			var attributeID int64
			err = tx.QueryRowContext(ctx, `INSERT INTO product_variant_values
				SELECT $1, attribute_id, id FROM product_attribute_values WHERE id=$2 RETURNING attribute_id`, variantID, valueID).Scan(&attributeID)
			if err != nil {
				writeCreateError(w, err)
				return
			}
			attributes[attributeID] = true
		}
	}
	keys := make([]int64, 0, len(attributes))
	for key := range attributes {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, strconv.FormatInt(key, 10))
	}
	if _, err = tx.ExecContext(ctx, `UPDATE products SET attribute_id=NULLIF($2,'') WHERE id=$1`, id, strings.Join(parts, ",")); err != nil {
		writeCreateError(w, err)
		return
	}
	sourceID := id
	if input.CopySource != nil {
		sourceID = *input.CopySource
	}
	if err = saveProductImages(ctx, tx, id, sourceID, input.Images); err != nil {
		imageError(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		writeCreateError(w, err)
		return
	}
	respond(w, http.StatusCreated, map[string]int64{"id": id})
}

func writeCreateError(w http.ResponseWriter, err error) {
	var dbErr *pq.Error
	if errors.Is(err, sql.ErrNoRows) || (errors.As(err, &dbErr) && (dbErr.Code == "23503" || dbErr.Code == "22021")) {
		respond(w, http.StatusBadRequest, map[string]string{"error": "invalid_reference"})
		return
	}
	if dbErr != nil && dbErr.Code == "23505" {
		respond(w, http.StatusConflict, map[string]string{"error": string(dbErr.Constraint)})
		return
	}
	fail(w, err)
}
