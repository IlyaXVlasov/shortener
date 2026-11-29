package main

import (
	"log"
	"net/http"

	"shortener/internal/app"
	"shortener/internal/storage"
)

func main() {
	store := storage.New()
	// base пока захардкожен, в идеале читать из env
	a := app.New(store, "http://localhost:8080")

	mux := http.NewServeMux()
	a.RegisterRoutes(mux)

	log.Println("shortener listening on :8080")
	if err := http.ListenAndServe(":8080", mux); err != nil {
		log.Fatal(err)
	}
}