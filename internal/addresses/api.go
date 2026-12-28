package addresses

import (
	"database/sql"
	"net/http"
)

func RegisterRoutes(mux *http.ServeMux, db *sql.DB, requireAdmin func(http.HandlerFunc) http.HandlerFunc) {
	mux.HandleFunc("GET /api/admin/addresses", requireAdmin(func(w http.ResponseWriter, req *http.Request) {
		adminList(db, w, req)
	}))
	mux.HandleFunc("PATCH /api/admin/addresses/{id}", requireAdmin(func(w http.ResponseWriter, req *http.Request) {
		saveAddress(db, w, req, true)
	}))
	mux.HandleFunc("GET /api/account/addresses", func(w http.ResponseWriter, req *http.Request) {
		listAddresses(db, w, req)
	})
	mux.HandleFunc("POST /api/account/addresses", func(w http.ResponseWriter, req *http.Request) {
		saveAddress(db, w, req, false)
	})
	mux.HandleFunc("PATCH /api/account/addresses/{id}", func(w http.ResponseWriter, req *http.Request) {
		saveAddress(db, w, req, false)
	})
}
