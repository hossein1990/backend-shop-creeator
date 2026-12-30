package categories

import (
	"database/sql"
	"net/http"
)

func RegisterRoutes(mux *http.ServeMux, db *sql.DB, requireAdmin func(http.HandlerFunc) http.HandlerFunc) {
	mux.HandleFunc("GET /api/categories", func(w http.ResponseWriter, req *http.Request) {
		list(db, w, req)
	})
	mux.HandleFunc("GET /api/category-images/{id}", func(w http.ResponseWriter, req *http.Request) {
		serveCategoryImage(db, w, req)
	})
	mux.HandleFunc("GET /api/admin/categories", requireAdmin(func(w http.ResponseWriter, req *http.Request) {
		list(db, w, req)
	}))
	mux.HandleFunc("POST /api/admin/categories", requireAdmin(func(w http.ResponseWriter, req *http.Request) {
		save(db, w, req)
	}))
	mux.HandleFunc("PUT /api/admin/categories/{id}", requireAdmin(func(w http.ResponseWriter, req *http.Request) {
		save(db, w, req)
	}))
	mux.HandleFunc("DELETE /api/admin/categories/{id}", requireAdmin(func(w http.ResponseWriter, req *http.Request) {
		remove(db, w, req)
	}))
}
