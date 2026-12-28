package addresses

import "time"

// Address is a saved delivery address owned by a user account.
type Address struct {
	ID              int64     `json:"id"`
	UserID          int64     `json:"-"`
	RecipientName   string    `json:"recipient_name"`
	RecipientMobile string    `json:"recipient_mobile"`
	Province        string    `json:"province"`
	City            string    `json:"city"`
	PostalCode      string    `json:"postal_code"`
	AddressLine     string    `json:"address_line"`
	IsDefault       bool      `json:"is_default"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}
