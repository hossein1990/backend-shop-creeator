package storefrontsettings

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"
)

type menuItem struct {
	Title    string     `json:"title"`
	Link     string     `json:"link"`
	Children []menuItem `json:"children,omitempty"`
}

func registerMenuRoutes(mux *http.ServeMux, db *sql.DB, admin func(http.HandlerFunc) http.HandlerFunc) {
	get := func(w http.ResponseWriter, r *http.Request) {
		rows, err := db.QueryContext(r.Context(), "SELECT placement, items FROM storefront_menus")
		if err != nil {
			fail(w, err)
			return
		}
		defer rows.Close()
		menus := map[string]json.RawMessage{"header": nil, "footer": nil}
		for rows.Next() {
			var placement string
			var items json.RawMessage
			if err := rows.Scan(&placement, &items); err != nil {
				fail(w, err)
				return
			}
			menus[placement] = items
		}
		if err := rows.Err(); err != nil {
			fail(w, err)
			return
		}
		respond(w, http.StatusOK, menus)
	}
	mux.HandleFunc("GET /api/storefront/menus", get)
	mux.HandleFunc("GET /api/admin/settings/menus", admin(get))
	mux.HandleFunc("PUT /api/admin/settings/menus/{placement}", admin(func(w http.ResponseWriter, r *http.Request) {
		placement := r.PathValue("placement")
		if placement != "header" && placement != "footer" {
			http.NotFound(w, r)
			return
		}
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10))
		decoder.DisallowUnknownFields()
		var items []menuItem
		if decoder.Decode(&items) != nil || items == nil || !errors.Is(decoder.Decode(new(json.RawMessage)), io.EOF) ||
			!normalizeMenu(items, true) {
			respond(w, http.StatusBadRequest, map[string]string{"error": "invalid_menu"})
			return
		}
		data, err := json.Marshal(items)
		if err == nil {
			_, err = db.ExecContext(r.Context(), `INSERT INTO storefront_menus (placement,items) VALUES ($1,$2::jsonb)
				ON CONFLICT (placement) DO UPDATE SET items=EXCLUDED.items`, placement, string(data))
		}
		if err != nil {
			fail(w, err)
			return
		}
		respond(w, http.StatusOK, map[string]any{"items": items})
	}))
}

func normalizeMenu(items []menuItem, root bool) bool {
	maxItems := 24
	if !root {
		maxItems = 12
	}
	if len(items) > maxItems {
		return false
	}
	for i := range items {
		item := &items[i]
		item.Title = strings.TrimSpace(item.Title)
		item.Link = strings.TrimSpace(item.Link)
		if item.Title == "" || utf8.RuneCountInString(item.Title) > 100 || strings.ContainsRune(item.Title, 0) ||
			!validMenuLink(item.Link) {
			return false
		}
		if len(item.Children) > 0 && (!root || !normalizeMenu(item.Children, false)) {
			return false
		}
	}
	return true
}

func validMenuLink(raw string) bool {
	if raw == "" || len(raw) > 2048 || strings.ContainsRune(raw, 0x5c) ||
		strings.IndexFunc(raw, unicode.IsControl) >= 0 {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil {
		return false
	}
	if strings.HasPrefix(raw, "/") {
		return !strings.HasPrefix(raw, "//") && u.Host == "" && u.Scheme == ""
	}
	return (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != ""
}
