package proxy

import (
	"bytes"
	"context"
	"io"
	"log"
	"net/http"
	"time"

	"github.com/deepakojha/project-sentinel/internal/circuitbreaker"
	"github.com/deepakojha/project-sentinel/internal/config"
	"github.com/deepakojha/project-sentinel/internal/telemetry"
)

// tryUpstream sends the request to the given URL with a context timeout.
// Returns the response and any error (including context deadline exceeded).
func tryUpstream(ctx context.Context, method, url string, body []byte, header http.Header, timeout time.Duration) (*http.Response, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, method, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}

	// Copy original headers
	for k, vv := range header {
		for _, v := range vv {
			req.Header.Add(k, v)
		}
	}

	return http.DefaultClient.Do(req)
}

// copyResponse writes the upstream response back to the client.
func copyResponse(w http.ResponseWriter, resp *http.Response) {
	defer resp.Body.Close()

	for k, vv := range resp.Header {
		for _, v := range vv {
			w.Header().Add(k, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	io.Copy(w, resp.Body)
}

// NewProxyHandler creates the main proxy handler with circuit breaker integration
// and a semaphore to bound concurrency.
func NewProxyHandler(cfg *config.Config, cb *circuitbreaker.CircuitBreaker, collector *telemetry.Collector) http.Handler {
	// Semaphore: buffered channel bounds max in-flight requests.
	// This is the primary memory constraint mechanism — by limiting goroutines,
	// we limit total memory usage and stay under the 128MB Docker limit.
	sem := make(chan struct{}, cfg.MaxConcurrentRequests)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Try to acquire semaphore (non-blocking)
		select {
		case sem <- struct{}{}:
			defer func() { <-sem }()
		default:
			http.Error(w, "service overloaded", http.StatusServiceUnavailable)
			return
		}

		collector.IncrActive()
		defer collector.DecrActive()

		// 1. Buffer request body upfront.
		//    Plain io.ReadAll into []byte — Go's GC handles cleanup.
		//    Body must be read before any upstream attempt so it can be
		//    replayed to the secondary if the primary fails/times out.
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "failed to read request body", http.StatusBadRequest)
			return
		}
		r.Body.Close()

		// 2. Check circuit breaker
		allowed, state := cb.Allow()

		// 3. If allowed (Closed or HalfOpen probe): try primary
		if allowed {
			start := time.Now()
			resp, err := tryUpstream(r.Context(), r.Method, cfg.PrimaryURL+r.URL.Path, body, r.Header, cfg.RequestTimeout)
			latency := time.Since(start)

			if err == nil && resp.StatusCode < 500 {
				// Primary succeeded
				cb.RecordSuccess()
				collector.RecordRequest("primary", latency, true)
				copyResponse(w, resp)
				return
			}

			// Primary failed or returned 5xx
			cb.RecordFailure()
			collector.RecordRequest("primary", latency, false)

			if resp != nil {
				resp.Body.Close()
			}

			log.Printf("[PROXY] Primary failed (state=%s, err=%v), falling back to secondary", state, err)
			// Fall through to secondary
		}

		// 4. Circuit Open, or primary failed: try secondary
		start := time.Now()
		resp, err := tryUpstream(r.Context(), r.Method, cfg.SecondaryURL+r.URL.Path, body, r.Header, 5*time.Second)
		latency := time.Since(start)

		if err == nil {
			collector.RecordRequest("secondary", latency, true)
			copyResponse(w, resp)
			return
		}

		// 5. Both failed
		collector.RecordRequest("secondary", latency, false)
		log.Printf("[PROXY] Both upstreams failed: %v", err)
		http.Error(w, "both upstreams unavailable", http.StatusBadGateway)
	})
}
