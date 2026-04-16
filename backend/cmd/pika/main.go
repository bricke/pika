package main

import (
	"flag"
	"log"
	"net/http"

	"pika/internal/api"
	"pika/internal/db"
	"pika/internal/workspace"
)

func main() {
	addr := flag.String("addr", ":8080", "listen address")
	dbPath := flag.String("db", "pika.db", "SQLite database path")
	wsPath := flag.String("workspace", workspace.DefaultPath, "workspace folder for project files")
	flag.Parse()

	database, err := db.Open(*dbPath)
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	defer database.Close()

	ws, err := workspace.New(*wsPath)
	if err != nil {
		log.Fatalf("open workspace: %v", err)
	}

	log.Printf("workspace: %s", ws.Root)

	handler := api.New(database, ws).Handler()

	log.Printf("pika listening on %s", *addr)
	if err := http.ListenAndServe(*addr, handler); err != nil {
		log.Fatalf("server: %v", err)
	}
}
