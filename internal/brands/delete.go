package brands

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
		fail(http.StatusBadRequest, "invalid_brand_id")
		return
	}
	err = db.QueryRowContext(req.Context(), "DELETE FROM brands WHERE id = $1 RETURNING id", id).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		fail(http.StatusNotFound, "brand_not_found")
		return
	}
	if err != nil {
		var dbErr *pq.Error
		if errors.As(err, &dbErr) && dbErr.Code == "23503" {
			fail(http.StatusConflict, "brand_in_use")
			return
		}
		log.Printf("delete brand: %v", err)
		fail(http.StatusInternalServerError, "internal_error")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
