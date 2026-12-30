package storefrontsettings

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"regexp"
)

type generalSettings struct {
	StoreName       string `json:"storeName"`
	Tagline         string `json:"tagline"`
	SupportPhone    string `json:"supportPhone"`
	SupportEmail    string `json:"supportEmail"`
	Address         string `json:"address"`
	Currency        string `json:"currency"`
	LogoURL         string `json:"logoUrl"`
	BrandColor      string `json:"brandColor"`
	MaintenanceMode bool   `json:"maintenanceMode"`
}

var logoPath = regexp.MustCompile("^/api/homepage/media/[1-9][0-9]{0,18}$")

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func RegisterRoutes(mux *http.ServeMux, db *sql.DB, admin func(http.HandlerFunc) http.HandlerFunc) {
	registerMenuRoutes(mux, db, admin)
	get := func(w http.ResponseWriter, r *http.Request) {
		var general json.RawMessage
		err := db.QueryRowContext(r.Context(), "SELECT settings FROM storefront_general_settings WHERE id=1").Scan(&general)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			fail(w, err)
			return
		}
		respond(w, http.StatusOK, map[string]any{"general": general})
	}
	mux.HandleFunc("GET /api/storefront/general", get)
	mux.HandleFunc("GET /api/admin/settings/general", admin(get))
	mux.HandleFunc("PUT /api/admin/settings/general", admin(func(w http.ResponseWriter, r *http.Request) {
		var general generalSettings
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10))
		decoder.DisallowUnknownFields()
		if decoder.Decode(&general) != nil || !errors.Is(decoder.Decode(new(json.RawMessage)), io.EOF) ||
			!hexColor.MatchString(general.BrandColor) ||
			(general.LogoURL != "" && !logoPath.MatchString(general.LogoURL)) ||
			(general.Currency != "IRT" && general.Currency != "IRR" && general.Currency != "TJS") {
			respond(w, http.StatusBadRequest, map[string]string{"error": "invalid_general_settings"})
			return
		}
		data, err := json.Marshal(general)
		if err == nil {
			_, err = db.ExecContext(r.Context(), `INSERT INTO storefront_general_settings (id,settings) VALUES (1,$1::jsonb)
				ON CONFLICT (id) DO UPDATE SET settings=EXCLUDED.settings`, string(data))
		}
		if err != nil {
			fail(w, err)
			return
		}
		respond(w, http.StatusOK, map[string]any{"general": general})
	}))
}

func fail(w http.ResponseWriter, err error) {
	log.Printf("storefront general settings: %v", err)
	respond(w, http.StatusInternalServerError, map[string]string{"error": "internal_error"})
}

func respond(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
