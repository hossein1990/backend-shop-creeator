package products

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"net/http"
	"strconv"

	"avin-style/backend/internal/categories"
)

const productBodyLimit = 6 << 20

var errInvalidImages = errors.New("invalid product images")
var errFeaturedRequired = errors.New("featured image required")

type productImageInput struct {
	ID         int64   `json:"id,omitempty"`
	Data       string  `json:"data,omitempty"`
	Slot       int     `json:"slot"`
	VariantKey *string `json:"variant_key,omitempty"`
}

func saveProductImages(ctx context.Context, tx *sql.Tx, id, sourceID int64, images []productImageInput) error {
	seen := make(map[int]bool, len(images))
	type imageRow struct {
		path      string
		slot      int
		variantID *int64
	}
	rows := make([]imageRow, 0, len(images))
	for _, image := range images {
		if image.Slot < 0 || image.Slot > math.MaxInt32 || seen[image.Slot] ||
			(image.Slot == 0 && image.VariantKey != nil) || (image.ID > 0) == (image.Data != "") {
			return errInvalidImages
		}
		seen[image.Slot] = true
		row := imageRow{path: image.Data, slot: image.Slot}
		if image.ID > 0 {
			err := tx.QueryRowContext(ctx, `SELECT image_path FROM product_images WHERE product_id=$1 AND id=$2`, sourceID, image.ID).Scan(&row.path)
			if errors.Is(err, sql.ErrNoRows) {
				return errInvalidImages
			}
			if err != nil {
				return err
			}
		} else if _, _, ok := categories.DecodeImage(image.Data); !ok {
			return errInvalidImages
		}
		if image.VariantKey != nil {
			err := tx.QueryRowContext(ctx, `SELECT id FROM product_variants WHERE product_id=$1 AND combination_key=$2`, id, *image.VariantKey).Scan(&row.variantID)
			if errors.Is(err, sql.ErrNoRows) {
				return errInvalidImages
			}
			if err != nil {
				return err
			}
		}
		rows = append(rows, row)
	}
	if !seen[0] {
		return errFeaturedRequired
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM product_images WHERE product_id=$1`, id); err != nil {
		return err
	}
	for _, row := range rows {
		if _, err := tx.ExecContext(ctx, `INSERT INTO product_images (product_id,variant_id,image_path,sort_order) VALUES ($1,$2,$3,$4)`,
			id, row.variantID, row.path, row.slot); err != nil {
			return err
		}
	}
	return nil
}

func imageError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errFeaturedRequired):
		respond(w, http.StatusBadRequest, map[string]string{"error": "featured_image_required"})
	case errors.Is(err, errInvalidImages):
		respond(w, http.StatusBadRequest, map[string]string{"error": "invalid_product_images"})
	default:
		fail(w, err)
	}
}

func serveProductImage(w http.ResponseWriter, r *http.Request, db *sql.DB) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		http.NotFound(w, r)
		return
	}
	var value string
	err = db.QueryRowContext(r.Context(), `SELECT i.image_path FROM product_images i JOIN products p ON p.id=i.product_id
		WHERE i.id=$1 AND p.deleted_at IS NULL AND starts_with(i.image_path,'data:')`, id).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		fail(w, err)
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
