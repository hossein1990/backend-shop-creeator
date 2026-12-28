package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"time"

	"avin-style/backend/internal/database"
	"avin-style/backend/internal/users"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	db, err := database.OpenPostgres(ctx, "postgres://accounting:12345678@127.0.0.1:5432/shop_createro?sslmode=disable")
	cancel()
	if err != nil {
		return err
	}
	defer db.Close()

	addr := os.Getenv("API_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}

	mux := http.NewServeMux()
	userRepository := users.NewRepository(db)
	mux.HandleFunc("POST /api/auth/login", userRepository.Login)
	mux.HandleFunc("POST /api/auth/register", userRepository.Register)
	mux.HandleFunc("PATCH /api/auth/password", userRepository.ChangePassword)
	mux.HandleFunc("GET /api/admin/access", userRepository.RequireAdmin(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("GET /api/admin/users", userRepository.RequireAdmin(userRepository.ListUsers))
	mux.HandleFunc("PATCH /api/admin/users/{id}", userRepository.RequireAdmin(userRepository.UpdateUser))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("{\"status\":\"ok\"}\n"))
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		w.Header().Set("Content-Type", "application/json")
		if err := db.PingContext(ctx); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("{\"status\":\"unavailable\"}\n"))
			return
		}
		_, _ = w.Write([]byte("{\"status\":\"ok\"}\n"))
	})

	server := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("API listening on %s", addr)
	return server.ListenAndServe()
}
