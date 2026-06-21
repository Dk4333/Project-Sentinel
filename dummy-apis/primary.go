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
		port = "8081"
	}

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		resp := response{
			Source:    "primary",
			Message:  "Response from Primary API",
			Timestamp: time.Now().UTC().Format(time.RFC3339Nano),
			Path:     r.URL.Path,
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(resp)

		log.Printf("[PRIMARY] %s %s → 200", r.Method, r.URL.Path)
	})

	addr := fmt.Sprintf(":%s", port)
	log.Printf("[PRIMARY] Starting on %s", addr)
	if err := http.ListenAndServe(addr, nil); err != nil {
		log.Fatalf("[PRIMARY] Failed to start: %v", err)
	}
}
