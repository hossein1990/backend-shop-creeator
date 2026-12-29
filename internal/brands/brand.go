package brands

import "time"

type Brand struct {
	ID          int64     `json:"id"`
	NameFa      string    `json:"name_fa"`
	NameEn      *string   `json:"name_en"`
	Slug        string    `json:"slug"`
	LogoText    *string   `json:"logo_text"`
	Description string    `json:"description"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}
