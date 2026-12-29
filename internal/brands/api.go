package brands

import (
	"database/sql"
	"net/http"
)

func RegisterRoutes(mux *http.ServeMux, db *sql.DB, requireAdmin func(http.HandlerFunc) http.HandlerFunc) {
	mux.HandleFunc("GET /api/admin/brands", requireAdmin(func(w http.ResponseWriter, req *http.Request) {
		list(db, w, req)
	}))
	mux.HandleFunc("POST /api/admin/brands", requireAdmin(func(w http.ResponseWriter, req *http.Request) {
		save(db, w, req)
	}))
	mux.HandleFunc("PUT /api/admin/brands/{id}", requireAdmin(func(w http.ResponseWriter, req *http.Request) {
		save(db, w, req)
	}))
	mux.HandleFunc("DELETE /api/admin/brands/{id}", requireAdmin(func(w http.ResponseWriter, req *http.Request) {
		remove(db, w, req)
	}))
}
