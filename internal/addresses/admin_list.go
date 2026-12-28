package addresses

import (
	"context"
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
)

type adminAddress struct {
	Address
	CustomerID   int64  `json:"customer_id"`
	CustomerName string `json:"customer_name"`
}

func adminList(db *sql.DB, w http.ResponseWriter, req *http.Request) {
	items, err := loadAdminAddresses(req.Context(), db)
	if err != nil {
		log.Printf("list customer addresses: %v", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(items)
}

func loadAdminAddresses(ctx context.Context, db *sql.DB) ([]adminAddress, error) {
	const query = `
		SELECT address.id, account.id, account.full_name, address.recipient_name,
		       address.recipient_mobile, address.province, address.city, address.postal_code,
		       address.address_line, address.is_default, address.created_at, address.updated_at
		FROM user_addresses AS address
		JOIN users AS account ON account.id = address.user_id
		ORDER BY address.created_at DESC, address.id DESC`
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []adminAddress{}
	for rows.Next() {
		var a adminAddress
		if err := rows.Scan(&a.ID, &a.CustomerID, &a.CustomerName, &a.RecipientName,
			&a.RecipientMobile, &a.Province, &a.City, &a.PostalCode, &a.AddressLine,
			&a.IsDefault, &a.CreatedAt, &a.UpdatedAt); err != nil {
			return nil, err
		}
		items = append(items, a)
	}
	return items, rows.Err()
}
