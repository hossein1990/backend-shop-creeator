package products

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
)

func deleteProduct(w http.ResponseWriter, r *http.Request, db *sql.DB) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		respond(w, http.StatusBadRequest, map[string]string{"error": "invalid_id"})
		return
	}
	var deletedID int64
	err = db.QueryRowContext(r.Context(), `UPDATE products
		SET deleted_at=COALESCE(deleted_at, now()), updated_at=CASE WHEN deleted_at IS NULL THEN now() ELSE updated_at END
		WHERE id=$1 RETURNING id`, id).Scan(&deletedID)
	if errors.Is(err, sql.ErrNoRows) {
		respond(w, http.StatusNotFound, map[string]string{"error": "product_not_found"})
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
