package categories

import (
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"

	"github.com/lib/pq"
)

func remove(db *sql.DB, w http.ResponseWriter, req *http.Request) {
	fail := func(status int, code string) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": code})
	}

	id, err := strconv.ParseInt(req.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		fail(http.StatusBadRequest, "invalid_category_id")
		return
	}

	var removed int64
	err = db.QueryRowContext(req.Context(),
		"DELETE FROM product_categories WHERE id = $1 RETURNING id", id).Scan(&removed)
	if errors.Is(err, sql.ErrNoRows) {
		fail(http.StatusNotFound, "category_not_found")
		return
	}
	if err != nil {
		var dbErr *pq.Error
		if errors.As(err, &dbErr) && dbErr.Code == "23503" {
			code := "category_in_use"
			if dbErr.Constraint == "product_categories_parent_id_fkey" {
				code = "category_has_children"
			}
			fail(http.StatusConflict, code)
			return
		}
		log.Printf("delete product category: %v", err)
		fail(http.StatusInternalServerError, "internal_error")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
