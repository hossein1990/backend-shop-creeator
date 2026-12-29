package products

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

func bulkStatus(w http.ResponseWriter, r *http.Request, db *sql.DB) {
	var changes []struct {
		ID     int64  `json:"id"`
		Status string `json:"status"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&changes) != nil || !errors.Is(decoder.Decode(new(json.RawMessage)), io.EOF) ||
		len(changes) == 0 || len(changes) > 20 {
		respond(w, http.StatusBadRequest, map[string]string{"error": "invalid_changes"})
		return
	}
	seen := make(map[int64]bool, len(changes))
	for _, change := range changes {
		if change.ID < 1 || seen[change.ID] || (change.Status != "draft" && change.Status != "published") {
			respond(w, http.StatusBadRequest, map[string]string{"error": "invalid_changes"})
			return
		}
		seen[change.ID] = true
	}
	ctx := r.Context()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		fail(w, err)
		return
	}
	defer tx.Rollback()
	for _, change := range changes {
		var id int64
		err = tx.QueryRowContext(ctx, `UPDATE products SET status=$2, updated_at=now() WHERE id=$1 AND deleted_at IS NULL RETURNING id`,
			change.ID, change.Status).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			respond(w, http.StatusConflict, map[string]string{"error": "product_not_found"})
			return
		}
		if err != nil {
			fail(w, err)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
