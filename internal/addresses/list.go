package addresses

import (
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
)

func listAddresses(db *sql.DB, w http.ResponseWriter, req *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	parts := strings.Fields(req.Header.Get("Authorization"))
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || len(parts[1]) != 43 {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	digest := sha256.Sum256([]byte(parts[1]))
	ctx := req.Context()
	var userID int64
	const sessionQuery = `SELECT account.id FROM user_sessions AS session
		JOIN users AS account ON account.id = session.user_id
		WHERE session.token_hash = $1 AND session.expires_at > now() AND account.active`
	err := db.QueryRowContext(ctx, sessionQuery, digest[:]).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	if err != nil {
		log.Printf("address list session: %v", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	const query = `SELECT id, recipient_name, recipient_mobile, province, city, postal_code,
		address_line, is_default, created_at, updated_at FROM user_addresses
		WHERE user_id = $1 ORDER BY is_default DESC, created_at DESC, id DESC`
	rows, err := db.QueryContext(ctx, query, userID)
	if err != nil {
		log.Printf("list addresses: %v", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	addresses := []Address{}
	for rows.Next() {
		var a Address
		if err := rows.Scan(&a.ID, &a.RecipientName, &a.RecipientMobile, &a.Province, &a.City,
			&a.PostalCode, &a.AddressLine, &a.IsDefault, &a.CreatedAt, &a.UpdatedAt); err != nil {
			log.Printf("scan address: %v", err)
			http.Error(w, "Internal Server Error", http.StatusInternalServerError)
			return
		}
		addresses = append(addresses, a)
	}
	if err := rows.Err(); err != nil {
		log.Printf("read addresses: %v", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(addresses)
}
