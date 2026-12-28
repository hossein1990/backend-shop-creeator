package addresses

import "time"

// Address is a saved delivery address owned by a user account.
type Address struct {
	ID              int64
	UserID          int64
	RecipientName   string
	RecipientMobile string
	Province        string
	City            string
	PostalCode      string
	AddressLine     string
	IsDefault       bool
	CreatedAt       time.Time
	UpdatedAt       time.Time
}
