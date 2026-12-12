package main

import (
	"context"
	"log"
	"net/http"

	"example.com/finance/gateway/internal/api"
	"example.com/finance/ledger"
)

func main() {
	l, err := ledger.New(context.Background())
	if err != nil {
		log.Fatalf("Failed to initialize Ledger dependencies: %v", err)
	}
	defer l.Close()

	handler := api.NewRouter(l)

	addr := ":8080"
	log.Printf("Gateway service started on %s", addr)
	if err := http.ListenAndServe(addr, handler); err != nil {
		log.Fatal(err)
	}
}
