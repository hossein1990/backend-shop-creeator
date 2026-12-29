package categories

import (
	"bytes"
	"database/sql"
	"encoding/base64"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"net/http"
	"strconv"
	"strings"
)

const maxImageBytes = 1 << 20

// Uploaded images are stored with their category and exposed by a short URL.
const imageURLColumn = `CASE WHEN starts_with(image_url, 'data:')
	THEN '/api/category-images/' || id::text || '?v=' || xmin::text ELSE image_url END`

// DecodeImage validates a JPEG or PNG data URL accepted by the image APIs.
func DecodeImage(value string) ([]byte, string, bool) {
	header, raw, ok := strings.Cut(value, ",")
	if !ok || (header != "data:image/jpeg;base64" && header != "data:image/png;base64") ||
		len(raw) > base64.StdEncoding.EncodedLen(maxImageBytes) {
		return nil, "", false
	}
	data, err := base64.StdEncoding.DecodeString(raw)
	if err != nil || len(data) > maxImageBytes {
		return nil, "", false
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width > 4096 || config.Height > 4096 ||
		config.Width < 1 || config.Height < 1 || header != "data:image/"+format+";base64" {
		return nil, "", false
	}
	return data, "image/" + format, true
}

func serveCategoryImage(db *sql.DB, w http.ResponseWriter, req *http.Request) {
	id, err := strconv.ParseInt(req.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		http.NotFound(w, req)
		return
	}
	var value string
	err = db.QueryRowContext(req.Context(),
		"SELECT image_url FROM product_categories WHERE id = $1 AND starts_with(image_url, 'data:')", id).Scan(&value)
	if err == sql.ErrNoRows {
		http.NotFound(w, req)
		return
	}
	if err != nil {
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	data, contentType, ok := DecodeImage(value)
	if !ok {
		http.NotFound(w, req)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(data)
}
