package telemetry

import (
	"sort"
	"sync"
	"time"
)

// MetricsSnapshot is the JSON payload sent to the frontend via WebSocket.
type MetricsSnapshot struct {
	Timestamp        int64   `json:"ts"`
	RPS              float64 `json:"rps"`
	ActiveRequests   int     `json:"active"`
	CircuitState     string  `json:"circuit_state"`
	PrimarySuccesses int64   `json:"primary_ok"`
	PrimaryFailures  int64   `json:"primary_fail"`
	FallbackRequests int64   `json:"fallback"`
	TotalRequests    int64   `json:"total"`
	AvgLatencyMs     float64 `json:"avg_latency_ms"`
	P99LatencyMs     float64 `json:"p99_latency_ms"`
	ActiveRoute      string  `json:"active_route"`
}

const latencyBufferSize = 1000

// Collector aggregates metrics from the proxy handler.
// All operations are protected by a single sync.Mutex — no atomics.
type Collector struct {
	mu sync.Mutex

	totalRequests    int64
	primarySuccesses int64
	primaryFailures  int64
	fallbackRequests int64
	activeRequests   int

	circuitState string

	// Ring buffer for latency tracking
	latencies    []float64
	latencyIndex int
	latencyFull  bool

	// RPS tracking: count requests in the current second
	rpsCount    int64
	rpsLastTime time.Time
	rpsValue    float64
}

// NewCollector creates a new metrics collector.
func NewCollector() *Collector {
	return &Collector{
		circuitState: "closed",
		latencies:    make([]float64, latencyBufferSize),
		rpsLastTime:  time.Now(),
	}
}

// RecordRequest records a completed request with its route, latency, and success status.
func (c *Collector) RecordRequest(route string, latency time.Duration, success bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.totalRequests++
	latencyMs := float64(latency.Microseconds()) / 1000.0

	switch route {
	case "primary":
		if success {
			c.primarySuccesses++
		} else {
			c.primaryFailures++
		}
	case "secondary":
		c.fallbackRequests++
	}

	// Record latency in ring buffer
	c.latencies[c.latencyIndex] = latencyMs
	c.latencyIndex = (c.latencyIndex + 1) % latencyBufferSize
	if c.latencyIndex == 0 {
		c.latencyFull = true
	}

	// Update RPS counter
	c.rpsCount++
}

// SetCircuitState updates the circuit state string.
// Called from the circuit breaker's onStateChange callback.
func (c *Collector) SetCircuitState(state string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.circuitState = state
}

// IncrActive increments the active request counter.
func (c *Collector) IncrActive() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.activeRequests++
}

// DecrActive decrements the active request counter.
func (c *Collector) DecrActive() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.activeRequests--
}

// Snapshot returns a point-in-time copy of all metrics.
func (c *Collector) Snapshot() MetricsSnapshot {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := time.Now()

	// Calculate RPS: requests since last snapshot
	elapsed := now.Sub(c.rpsLastTime).Seconds()
	if elapsed > 0 {
		c.rpsValue = float64(c.rpsCount) / elapsed
	}
	c.rpsCount = 0
	c.rpsLastTime = now

	// Calculate average and p99 latency
	var avgLatency, p99Latency float64
	count := c.latencyCount()
	if count > 0 {
		// Copy latencies for sorting (don't sort the ring buffer itself)
		sorted := make([]float64, count)
		if c.latencyFull {
			copy(sorted, c.latencies)
		} else {
			copy(sorted, c.latencies[:c.latencyIndex])
		}

		// Average
		var sum float64
		for _, v := range sorted {
			sum += v
		}
		avgLatency = sum / float64(count)

		// P99
		sort.Float64s(sorted)
		p99Index := int(float64(count) * 0.99)
		if p99Index >= count {
			p99Index = count - 1
		}
		p99Latency = sorted[p99Index]
	}

	// Determine active route
	activeRoute := "primary"
	if c.circuitState == "open" || c.circuitState == "half_open" {
		activeRoute = "secondary"
	}

	return MetricsSnapshot{
		Timestamp:        now.UnixMilli(),
		RPS:              c.rpsValue,
		ActiveRequests:   c.activeRequests,
		CircuitState:     c.circuitState,
		PrimarySuccesses: c.primarySuccesses,
		PrimaryFailures:  c.primaryFailures,
		FallbackRequests: c.fallbackRequests,
		TotalRequests:    c.totalRequests,
		AvgLatencyMs:     avgLatency,
		P99LatencyMs:     p99Latency,
		ActiveRoute:      activeRoute,
	}
}

// latencyCount returns how many latency samples are in the ring buffer.
func (c *Collector) latencyCount() int {
	if c.latencyFull {
		return latencyBufferSize
	}
	return c.latencyIndex
}
