package main

import (
	"log"
	"net/http"
	"os"

	"backend/pkg/db/sqlite"
	"backend/pkg/handlers"
	"backend/pkg/router"
	"backend/pkg/websocket"
)

func main() {
	dbPath := getEnv("DB_PATH", "data/socialnetwork.db")
	migrationsPath := getEnv("MIGRATIONS_PATH", "pkg/db/migrations/sqlite")

	db, err := sqlite.Open(dbPath, migrationsPath)
	if err != nil {
		log.Fatalf("failed to open db: %v", err)
	}
	defer db.Close()

	hub := websocket.NewHub(db)
	handlers.SetHub(hub)
	r := router.New(db, hub)

	port := getEnv("PORT", "8080")
	log.Printf("Server listening on :%s", port)
	if err := http.ListenAndServe(":"+port, r); err != nil {
		log.Fatalf("server error: %v", err)
	}
}

func getEnv(key, def string) string {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	return v
}
