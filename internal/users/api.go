package users

import "net/http"

func (r *Repository) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/auth/login", r.Login)
	mux.HandleFunc("POST /api/auth/register", r.Register)
	mux.HandleFunc("PATCH /api/auth/password", r.ChangePassword)
	mux.HandleFunc("PATCH /api/auth/profile", r.UpdateProfile)
	mux.HandleFunc("GET /api/admin/access", r.RequireAdmin(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("GET /api/admin/users", r.RequireAdmin(r.ListUsers))
	mux.HandleFunc("PATCH /api/admin/users/{id}", r.RequireAdmin(r.UpdateUser))
}
