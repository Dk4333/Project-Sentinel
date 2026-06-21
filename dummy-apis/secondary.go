package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"
)

type response struct {
	Source    string `json:"source"`
	Message  string `json:"message"`
	Timestamp string `json:"timestamp"`
	Path     string `json:"path"`
}

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8082"
	}

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		resp := response{
			Source:    "secondary",
			Message:  "Response from Secondary API",
			Timestamp: time.Now().UTC().Format(time.RFC3339Nano),
			Path:     r.URL.Path,
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(resp)

		log.Printf("[SECONDARY] %s %s → 200", r.Method, r.URL.Path)
	})

	addr := fmt.Sprintf(":%s", port)
	log.Printf("[SECONDARY] Starting on %s", addr)
	if err := http.ListenAndServe(addr, nil); err != nil {
		log.Fatalf("[SECONDARY] Failed to start: %v", err)
	}
}
