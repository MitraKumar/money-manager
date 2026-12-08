package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"github.com/MitraKumar/money-manager/internal/httpapi"
	"github.com/MitraKumar/money-manager/internal/webassets"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	mux := http.NewServeMux()
	httpapi.Register(mux)
	if err := webassets.Register(mux); err != nil {
		log.Fatal(err)
	}

	server := &http.Server{
		Addr:              ":" + port,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("Listening on port %s", port)
	log.Fatal(server.ListenAndServe())
}
