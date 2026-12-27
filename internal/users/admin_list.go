package users

import (
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"time"
)

type adminUserRow struct {
	ID        string    `json:"id"`
	FullName  string    `json:"full_name"`
	Mobile    string    `json:"mobile"`
	UserType  int16     `json:"user_type"`
	Active    bool      `json:"active"`
	CreatedAt time.Time `json:"created_at"`
}

func (r *Repository) ListUsers(w http.ResponseWriter, req *http.Request) {
	query := req.URL.Query()
	limit, offset := 25, 0
	var err error
	if query.Has("limit") {
		limit, err = strconv.Atoi(query.Get("limit"))
		if err != nil || limit < 1 || limit > 100 {
			http.Error(w, "limit must be between 1 and 100", http.StatusBadRequest)
			return
		}
	}
	if query.Has("offset") {
		offset, err = strconv.Atoi(query.Get("offset"))
		if err != nil || offset < 0 {
			http.Error(w, "offset must be a non-negative integer", http.StatusBadRequest)
			return
		}
	}

	const statement = `
		SELECT id, full_name, mobile, user_type, active, created_at
		FROM users
		ORDER BY created_at DESC, id DESC
		LIMIT $1 OFFSET $2`
	items, err := r.listUsers(req, statement, limit+1, offset)
	if err != nil {
		log.Printf("list users: %v", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}

	hasMore := len(items) > limit
	if hasMore {
		items = items[:limit]
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"users": items, "limit": limit, "offset": offset, "has_more": hasMore,
	})
}

func (r *Repository) listUsers(req *http.Request, statement string, limit, offset int) ([]adminUserRow, error) {
	rows, err := r.db.QueryContext(req.Context(), statement, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]adminUserRow, 0, limit)
	for rows.Next() {
		var user adminUserRow
		err := rows.Scan(&user.ID, &user.FullName, &user.Mobile, &user.UserType, &user.Active, &user.CreatedAt)
		if err != nil {
			return nil, err
		}
		items = append(items, user)
	}
	return items, rows.Err()
}
