package seo

import (
	"context"
	"database/sql"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
)

type settings struct {
	Title         string   `json:"metaTitle"`
	Description   string   `json:"metaDescription"`
	Keywords      []string `json:"keywords"`
	Canonical     string   `json:"canonicalUrl"`
	ProductTitle  string   `json:"productTitlePattern"`
	OGTitle       string   `json:"ogTitle"`
	OGImage       string   `json:"ogImage"`
	AllowIndexing bool     `json:"allowIndexing"`
	AutoSitemap   bool     `json:"autoSitemap"`
	Verification  string   `json:"googleVerificationCode"`
}

func RegisterRoutes(mux *http.ServeMux, db *sql.DB, admin func(http.HandlerFunc) http.HandlerFunc) {
	get := func(w http.ResponseWriter, r *http.Request) {
		item, err := load(r.Context(), db)
		if err != nil {
			failed(w, err)
			return
		}
		write(w, http.StatusOK, map[string]any{"seo": item})
	}
	mux.HandleFunc("GET /api/storefront/seo", get)
	mux.HandleFunc("GET /api/admin/settings/seo", admin(get))
	mux.HandleFunc("PUT /api/admin/settings/seo", admin(func(w http.ResponseWriter, r *http.Request) { save(w, r, db) }))
	mux.HandleFunc("GET /sitemap.xml", func(w http.ResponseWriter, r *http.Request) { sitemap(w, r, db) })
}

func load(ctx context.Context, db *sql.DB) (*settings, error) {
	var raw []byte
	err := db.QueryRowContext(ctx, "SELECT settings FROM storefront_seo WHERE id=1").Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var item settings
	if err = json.Unmarshal(raw, &item); err != nil {
		return nil, err
	}
	return &item, nil
}

func save(w http.ResponseWriter, r *http.Request, db *sql.DB) {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	decoder.DisallowUnknownFields()
	var item settings
	if decoder.Decode(&item) != nil || !errors.Is(decoder.Decode(new(json.RawMessage)), io.EOF) {
		write(w, http.StatusBadRequest, map[string]string{"error": "invalid_seo"})
		return
	}
	item.Canonical = strings.TrimRight(strings.TrimSpace(item.Canonical), "/")
	item.OGImage = strings.TrimSpace(item.OGImage)
	item.Verification = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(item.Verification), "google-site-verification="))
	if item.Keywords == nil {
		item.Keywords = []string{}
	}
	if item.Canonical != "" && origin(item.Canonical) == nil {
		write(w, http.StatusBadRequest, map[string]string{"error": "invalid_canonical"})
		return
	}
	if item.OGImage != "" && !validImageURL(item.OGImage) {
		write(w, http.StatusBadRequest, map[string]string{"error": "invalid_og_image"})
		return
	}
	data, err := json.Marshal(item)
	if err != nil {
		failed(w, err)
		return
	}
	_, err = db.ExecContext(r.Context(), `INSERT INTO storefront_seo (id,settings) VALUES (1,$1::jsonb)
		ON CONFLICT (id) DO UPDATE SET settings=EXCLUDED.settings`, string(data))
	if err != nil {
		failed(w, err)
		return
	}
	write(w, http.StatusOK, map[string]any{"seo": item})
}

func origin(raw string) *url.URL {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") ||
		(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return nil
	}
	return u
}

func validImageURL(raw string) bool {
	if strings.ContainsRune(raw, '\\') {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil {
		return false
	}
	if u.Host == "" {
		return u.Scheme == "" && strings.HasPrefix(raw, "/") && !strings.HasPrefix(raw, "//")
	}
	return u.Scheme == "http" || u.Scheme == "https"
}

func sitemap(w http.ResponseWriter, r *http.Request, db *sql.DB) {
	item, err := load(r.Context(), db)
	if err != nil {
		failed(w, err)
		return
	}
	if item == nil || !item.AutoSitemap || !item.AllowIndexing || origin(item.Canonical) == nil {
		http.NotFound(w, r)
		return
	}
	type entry struct {
		Location string `xml:"loc"`
	}
	result := struct {
		XMLName xml.Name `xml:"urlset"`
		NS      string   `xml:"xmlns,attr"`
		URLs    []entry  `xml:"url"`
	}{NS: "http://www.sitemaps.org/schemas/sitemap/0.9", URLs: []entry{{item.Canonical + "/"}, {item.Canonical + "/products"}}}
	rows, err := db.QueryContext(r.Context(), `SELECT slug FROM product_categories ORDER BY id`)
	if err != nil {
		failed(w, err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var slug string
		if err = rows.Scan(&slug); err != nil {
			failed(w, err)
			return
		}
		result.URLs = append(result.URLs, entry{item.Canonical + "/category/" + url.PathEscape(slug)})
	}
	if err = rows.Err(); err != nil {
		failed(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	_, _ = io.WriteString(w, xml.Header)
	_ = xml.NewEncoder(w).Encode(result)
}

func failed(w http.ResponseWriter, err error) {
	log.Printf("storefront seo: %v", err)
	write(w, http.StatusInternalServerError, map[string]string{"error": "internal_error"})
}

func write(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}
