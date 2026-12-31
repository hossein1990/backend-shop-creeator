package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"time"

	"avin-style/backend/internal/addresses"
	"avin-style/backend/internal/attributes"
	"avin-style/backend/internal/brands"
	"avin-style/backend/internal/categories"
	"avin-style/backend/internal/database"
	"avin-style/backend/internal/health"
	"avin-style/backend/internal/homepage"
	"avin-style/backend/internal/products"
	"avin-style/backend/internal/seo"
	"avin-style/backend/internal/shipping"
	"avin-style/backend/internal/storefrontsettings"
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
	migrationCtx, stopMigration := context.WithTimeout(context.Background(), 5*time.Second)
	defer stopMigration()
	if err := storefrontsettings.EnsureMenuTitles(migrationCtx, db); err != nil {
		return err
	}

	addr := os.Getenv("API_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}

	mux := http.NewServeMux()
	userRepository := users.NewRepository(db)
	userRepository.RegisterRoutes(mux)
	addresses.RegisterRoutes(mux, db, userRepository.RequireAdmin)
	attributes.RegisterRoutes(mux, db, userRepository.RequireAdmin)
	brands.RegisterRoutes(mux, db, userRepository.RequireAdmin)
	categories.RegisterRoutes(mux, db, userRepository.RequireAdmin)
	health.RegisterRoutes(mux, db)
	homepage.RegisterRoutes(mux, db, userRepository.RequireAdmin)
	products.RegisterRoutes(mux, db, userRepository.RequireAdmin)
	shipping.RegisterRoutes(mux, db, userRepository.RequireAdmin)
	seo.RegisterRoutes(mux, db, userRepository.RequireAdmin)
	storefrontsettings.RegisterRoutes(mux, db, userRepository.RequireAdmin)

	server := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("API listening on %s", addr)
	return server.ListenAndServe()
}
