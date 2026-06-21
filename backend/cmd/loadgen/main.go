package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

func main() {
	url := flag.String("url", "http://localhost:8080/test", "Target URL to load test")
	concurrency := flag.Int("concurrency", 50, "Number of concurrent workers")
	duration := flag.Duration("duration", 30*time.Second, "Duration of the load test")
	rps := flag.Int("rps", 100, "Target requests per second")
	flag.Parse()

	log.Printf("[LOADGEN] Starting: url=%s concurrency=%d duration=%s rps=%d",
		*url, *concurrency, *duration, *rps)

	var (
		totalSent     int64
		totalSuccess  int64
		totalFailure  int64
		totalLatencyUs int64
	)

	// Rate limiter
	interval := time.Second / time.Duration(*rps)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	// Stop signal
	stop := make(chan struct{})
	go func() {
		time.Sleep(*duration)
		close(stop)
	}()

	// Worker pool
	work := make(chan struct{}, *concurrency*2)
	var wg sync.WaitGroup

	for i := 0; i < *concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			client := &http.Client{Timeout: 10 * time.Second}

			for range work {
				start := time.Now()
				resp, err := client.Get(*url)
				latency := time.Since(start)

				atomic.AddInt64(&totalSent, 1)
				atomic.AddInt64(&totalLatencyUs, int64(latency.Microseconds()))

				if err != nil || resp.StatusCode >= 500 {
					atomic.AddInt64(&totalFailure, 1)
				} else {
					atomic.AddInt64(&totalSuccess, 1)
				}

				if resp != nil {
					io.Copy(io.Discard, resp.Body)
					resp.Body.Close()
				}
			}
		}()
	}

	// Stats printer
	go func() {
		statsTicker := time.NewTicker(2 * time.Second)
		defer statsTicker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-statsTicker.C:
				sent := atomic.LoadInt64(&totalSent)
				success := atomic.LoadInt64(&totalSuccess)
				failure := atomic.LoadInt64(&totalFailure)
				latUs := atomic.LoadInt64(&totalLatencyUs)
				var avgMs float64
				if sent > 0 {
					avgMs = float64(latUs) / float64(sent) / 1000.0
				}
				fmt.Printf("[LOADGEN] sent=%d success=%d fail=%d avg_latency=%.1fms\n",
					sent, success, failure, avgMs)
			}
		}
	}()

	// Dispatch loop
loop:
	for {
		select {
		case <-stop:
			break loop
		case <-ticker.C:
			select {
			case work <- struct{}{}:
			default:
				// Workers are all busy, skip this tick
			}
		}
	}

	close(work)
	wg.Wait()

	// Final stats
	sent := atomic.LoadInt64(&totalSent)
	success := atomic.LoadInt64(&totalSuccess)
	failure := atomic.LoadInt64(&totalFailure)
	latUs := atomic.LoadInt64(&totalLatencyUs)
	var avgMs float64
	if sent > 0 {
		avgMs = float64(latUs) / float64(sent) / 1000.0
	}

	log.Printf("[LOADGEN] Complete!")
	log.Printf("  Total:   %d requests", sent)
	log.Printf("  Success: %d (%.1f%%)", success, float64(success)/float64(sent)*100)
	log.Printf("  Failure: %d (%.1f%%)", failure, float64(failure)/float64(sent)*100)
	log.Printf("  Avg Lat: %.1f ms", avgMs)
}
