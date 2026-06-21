package circuitbreaker

import (
	"fmt"
	"sync"
	"time"
)

// State represents the circuit breaker state.
type State int

const (
	StateClosed   State = iota // Normal operation — requests flow to primary
	StateOpen                  // Failure threshold exceeded — requests go to secondary
	StateHalfOpen              // Recovery probe — one request tests primary
)

// String returns a human-readable state name.
func (s State) String() string {
	switch s {
	case StateClosed:
		return "closed"
	case StateOpen:
		return "open"
	case StateHalfOpen:
		return "half_open"
	default:
		return "unknown"
	}
}

// Metrics holds a snapshot of the circuit breaker's current state.
type Metrics struct {
	State        State
	FailureRate  float64
	TotalRequests int
	Failures     int
	Successes    int
}

// Config holds the configurable parameters for the circuit breaker.
type Config struct {
	WindowSize       time.Duration // Sliding window duration (e.g., 10s)
	NumBuckets       int           // Number of buckets in the window (e.g., 10)
	FailureThreshold float64       // Failure rate to trip (e.g., 0.5 = 50%)
	MinRequests      int           // Minimum requests before evaluating threshold
	OpenDuration     time.Duration // How long to stay Open before probing (e.g., 15s)
}

// CircuitBreaker implements the circuit breaker pattern with Closed, Open, and
// Half-Open states. All operations are protected by a single sync.Mutex.
type CircuitBreaker struct {
	mu            sync.Mutex
	state         State
	window        *SlidingWindow
	config        Config
	openedAt      time.Time
	probeInFlight bool
	onStateChange func(from, to State)
}

// New creates a new CircuitBreaker with the given configuration.
func New(cfg Config) *CircuitBreaker {
	return &CircuitBreaker{
		state:  StateClosed,
		window: NewSlidingWindow(cfg.WindowSize, cfg.NumBuckets),
		config: cfg,
	}
}

// OnStateChange registers a callback that fires on state transitions.
func (cb *CircuitBreaker) OnStateChange(fn func(from, to State)) {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	cb.onStateChange = fn
}

// transition moves the circuit breaker to a new state and fires the callback.
// Must be called with mu held.
func (cb *CircuitBreaker) transition(to State) {
	if cb.state == to {
		return
	}
	from := cb.state
	cb.state = to

	if to == StateOpen {
		cb.openedAt = time.Now()
	}

	if cb.onStateChange != nil {
		// Fire callback without holding the lock to avoid deadlocks
		fn := cb.onStateChange
		cb.mu.Unlock()
		fn(from, to)
		cb.mu.Lock()
	}
}

// Allow checks whether a request should be allowed through.
// Returns (allowed, currentState).
//
// - Closed: always allow
// - Open: allow if OpenDuration has elapsed (transitions to HalfOpen)
// - HalfOpen: allow exactly 1 probe; all others are denied
func (cb *CircuitBreaker) Allow() (bool, State) {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	switch cb.state {
	case StateClosed:
		return true, StateClosed

	case StateOpen:
		if time.Since(cb.openedAt) >= cb.config.OpenDuration {
			cb.transition(StateHalfOpen)
			cb.probeInFlight = true
			return true, StateHalfOpen
		}
		return false, StateOpen

	case StateHalfOpen:
		if !cb.probeInFlight {
			cb.probeInFlight = true
			return true, StateHalfOpen
		}
		// Another probe is already in flight — deny this request
		return false, StateHalfOpen

	default:
		return false, cb.state
	}
}

// RecordSuccess records a successful request.
//
// - In Closed: records to the window (no state change)
// - In HalfOpen: clears probe flag, transitions to Closed, resets window
func (cb *CircuitBreaker) RecordSuccess() {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	switch cb.state {
	case StateClosed:
		cb.window.RecordSuccess()

	case StateHalfOpen:
		cb.probeInFlight = false
		cb.window.Reset()
		cb.transition(StateClosed)
	}
}

// RecordFailure records a failed request.
//
// - In Closed: records to window; if failure rate exceeds threshold (and
//   minimum requests met), transitions to Open
// - In HalfOpen: clears probe flag, immediately transitions back to Open
func (cb *CircuitBreaker) RecordFailure() {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	switch cb.state {
	case StateClosed:
		cb.window.RecordFailure()

		// Check if we should trip the breaker.
		// Safe to call these — cb.mu is held, so no other goroutine
		// can modify the window between these calls.
		if cb.window.TotalRequests() >= cb.config.MinRequests {
			if cb.window.FailureRate() >= cb.config.FailureThreshold {
				cb.transition(StateOpen)
			}
		}

	case StateHalfOpen:
		cb.probeInFlight = false
		cb.transition(StateOpen)
	}
}

// State returns the current circuit breaker state.
func (cb *CircuitBreaker) State() State {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	return cb.state
}

// GetMetrics returns a snapshot of the circuit breaker's current metrics.
func (cb *CircuitBreaker) GetMetrics() Metrics {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	total := cb.window.TotalRequests()
	failures := cb.window.Failures()
	successes := cb.window.Successes()
	var failureRate float64
	if total > 0 {
		failureRate = float64(failures) / float64(total)
	}

	return Metrics{
		State:         cb.state,
		FailureRate:   failureRate,
		TotalRequests: total,
		Failures:      failures,
		Successes:     successes,
	}
}

// ManualTrip forces the circuit breaker into the Open state.
// Useful for debugging and demo purposes.
func (cb *CircuitBreaker) ManualTrip() {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	cb.transition(StateOpen)
}

// ManualReset forces the circuit breaker back to the Closed state.
// Useful for debugging and demo purposes.
func (cb *CircuitBreaker) ManualReset() {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	cb.probeInFlight = false
	cb.window.Reset()
	cb.transition(StateClosed)
}

// String returns a debug-friendly representation.
func (cb *CircuitBreaker) String() string {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	return fmt.Sprintf("CircuitBreaker{state=%s, probeInFlight=%v}", cb.state, cb.probeInFlight)
}
