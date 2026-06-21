package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/deepakojha/project-sentinel/internal/circuitbreaker"
	"github.com/deepakojha/project-sentinel/internal/config"
	"github.com/deepakojha/project-sentinel/internal/proxy"
	"github.com/deepakojha/project-sentinel/internal/telemetry"
)

func main() {
	// 1. Load configuration
	cfg := config.Load()
	log.Printf("[SENTINEL] Starting with config:")
	log.Printf("  PrimaryURL:     %s", cfg.PrimaryURL)
	log.Printf("  SecondaryURL:   %s", cfg.SecondaryURL)
	log.Printf("  ListenAddr:     %s", cfg.ListenAddr)
	log.Printf("  RequestTimeout: %s", cfg.RequestTimeout)
	log.Printf("  MaxConcurrent:  %d", cfg.MaxConcurrentRequests)

	// 2. Create circuit breaker
	cb := circuitbreaker.New(circuitbreaker.Config{
		WindowSize:       cfg.CBWindowSize,
		NumBuckets:       cfg.CBNumBuckets,
		FailureThreshold: cfg.CBFailureThreshold,
		MinRequests:      cfg.CBMinRequests,
		OpenDuration:     cfg.CBOpenDuration,
	})

	// 3. Create telemetry collector and wire state change callback
	collector := telemetry.NewCollector()
	cb.OnStateChange(func(from, to circuitbreaker.State) {
		collector.SetCircuitState(to.String())
		log.Printf("[CIRCUIT] State changed: %s → %s", from, to)
	})

	// 4. Create WebSocket hub and start broadcast
	hub := telemetry.NewHub(collector)
	go hub.StartBroadcast(100 * time.Millisecond)

	// 5. Set up HTTP mux
	mux := http.NewServeMux()

	// WebSocket endpoint
	mux.HandleFunc("/ws", hub.HandleWS)

	// Health check
	mux.HandleFunc("/api/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{
			"status": "ok",
			"circuit": cb.State().String(),
		})
	})

	// One-shot metrics (for debugging)
	mux.HandleFunc("/api/metrics", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(collector.Snapshot())
	})

	// Manual circuit breaker control (for demos and debugging)
	mux.HandleFunc("/api/circuit", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		var req struct {
			Action string `json:"action"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid JSON", http.StatusBadRequest)
			return
		}

		switch req.Action {
		case "trip":
			cb.ManualTrip()
			log.Printf("[CIRCUIT] Manually tripped to Open")
		case "reset":
			cb.ManualReset()
			log.Printf("[CIRCUIT] Manually reset to Closed")
		default:
			http.Error(w, "action must be 'trip' or 'reset'", http.StatusBadRequest)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{
			"status": "ok",
			"circuit": cb.State().String(),
		})
	})

	// Proxy handler (catch-all for all other paths)
	proxyHandler := proxy.NewProxyHandler(cfg, cb, collector)
	mux.Handle("/", proxyHandler)

	// 6. Start HTTP server with graceful shutdown
	server := &http.Server{
		Addr:    cfg.ListenAddr,
		Handler: mux,
	}

	// Graceful shutdown on SIGINT/SIGTERM
	go func() {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		sig := <-sigCh
		log.Printf("[SENTINEL] Received %s, shutting down...", sig)

		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		server.Shutdown(ctx)
	}()

	log.Printf("[SENTINEL] Listening on %s", cfg.ListenAddr)
	if err := server.ListenAndServe(); err != http.ErrServerClosed {
		log.Fatalf("[SENTINEL] Server error: %v", err)
	}
	log.Println("[SENTINEL] Server stopped")
}
