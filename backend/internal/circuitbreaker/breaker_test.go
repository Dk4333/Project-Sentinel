package circuitbreaker

import (
	"sync"
	"testing"
	"time"
)

func defaultConfig() Config {
	return Config{
		WindowSize:       2 * time.Second,
		NumBuckets:       10,
		FailureThreshold: 0.5,
		MinRequests:      5,
		OpenDuration:     500 * time.Millisecond, // Short for tests
	}
}

func TestClosedToOpen(t *testing.T) {
	cb := New(defaultConfig())

	// Record 3 successes + 5 failures = 8 total, 62.5% failure rate → should trip
	for i := 0; i < 3; i++ {
		allowed, _ := cb.Allow()
		if !allowed {
			t.Fatal("expected request to be allowed in Closed state")
		}
		cb.RecordSuccess()
	}

	for i := 0; i < 5; i++ {
		allowed, _ := cb.Allow()
		if !allowed {
			t.Fatal("expected request to be allowed in Closed state")
		}
		cb.RecordFailure()
	}

	state := cb.State()
	if state != StateOpen {
		t.Fatalf("expected StateOpen, got %s", state)
	}
}

func TestBelowMinRequests(t *testing.T) {
	cb := New(defaultConfig())

	// Record 3 failures (below MinRequests=5) — should NOT trip
	for i := 0; i < 3; i++ {
		cb.Allow()
		cb.RecordFailure()
	}

	state := cb.State()
	if state != StateClosed {
		t.Fatalf("expected StateClosed (below min requests), got %s", state)
	}
}

func TestOpenToHalfOpen(t *testing.T) {
	cb := New(defaultConfig())

	// Trip the breaker
	for i := 0; i < 5; i++ {
		cb.Allow()
		cb.RecordFailure()
	}

	if cb.State() != StateOpen {
		t.Fatal("expected StateOpen after failures")
	}

	// Requests should be denied while Open
	allowed, state := cb.Allow()
	if allowed {
		t.Fatal("expected request to be denied in Open state")
	}
	if state != StateOpen {
		t.Fatalf("expected StateOpen, got %s", state)
	}

	// Wait for OpenDuration to expire
	time.Sleep(600 * time.Millisecond)

	// Next request should be allowed (probe) and state should be HalfOpen
	allowed, state = cb.Allow()
	if !allowed {
		t.Fatal("expected probe request to be allowed after OpenDuration")
	}
	if state != StateHalfOpen {
		t.Fatalf("expected StateHalfOpen, got %s", state)
	}
}

func TestHalfOpenToClosed(t *testing.T) {
	cb := New(defaultConfig())

	// Trip the breaker
	for i := 0; i < 5; i++ {
		cb.Allow()
		cb.RecordFailure()
	}

	// Wait for OpenDuration
	time.Sleep(600 * time.Millisecond)

	// Allow the probe
	allowed, _ := cb.Allow()
	if !allowed {
		t.Fatal("expected probe to be allowed")
	}

	// Probe succeeds → should transition to Closed
	cb.RecordSuccess()

	state := cb.State()
	if state != StateClosed {
		t.Fatalf("expected StateClosed after successful probe, got %s", state)
	}
}

func TestHalfOpenToOpen(t *testing.T) {
	cb := New(defaultConfig())

	// Trip the breaker
	for i := 0; i < 5; i++ {
		cb.Allow()
		cb.RecordFailure()
	}

	// Wait for OpenDuration
	time.Sleep(600 * time.Millisecond)

	// Allow the probe
	allowed, _ := cb.Allow()
	if !allowed {
		t.Fatal("expected probe to be allowed")
	}

	// Probe fails → should transition back to Open
	cb.RecordFailure()

	state := cb.State()
	if state != StateOpen {
		t.Fatalf("expected StateOpen after failed probe, got %s", state)
	}
}

func TestHalfOpenSingleProbe(t *testing.T) {
	cb := New(defaultConfig())

	// Trip the breaker
	for i := 0; i < 5; i++ {
		cb.Allow()
		cb.RecordFailure()
	}

	// Wait for OpenDuration
	time.Sleep(600 * time.Millisecond)

	// First request should be allowed (probe)
	allowed1, _ := cb.Allow()
	if !allowed1 {
		t.Fatal("expected first request (probe) to be allowed")
	}

	// Second request should be denied (probe already in flight)
	allowed2, state2 := cb.Allow()
	if allowed2 {
		t.Fatal("expected second request to be denied while probe is in flight")
	}
	if state2 != StateHalfOpen {
		t.Fatalf("expected StateHalfOpen, got %s", state2)
	}
}

func TestSlidingWindowExpiry(t *testing.T) {
	cfg := defaultConfig()
	cfg.WindowSize = 1 * time.Second
	cfg.NumBuckets = 5
	cb := New(cfg)

	// Record 5 failures → trips to Open
	for i := 0; i < 5; i++ {
		cb.Allow()
		cb.RecordFailure()
	}

	if cb.State() != StateOpen {
		t.Fatal("expected StateOpen")
	}

	// Wait for OpenDuration to expire, then recover
	time.Sleep(600 * time.Millisecond)
	cb.Allow()
	cb.RecordSuccess() // → Closed

	// Wait for the old failures to expire from the window
	time.Sleep(1100 * time.Millisecond)

	// Now record a few requests — should NOT trip because old failures expired
	for i := 0; i < 3; i++ {
		cb.Allow()
		cb.RecordSuccess()
	}
	cb.Allow()
	cb.RecordFailure()

	// 1 failure out of 4 = 25% — below 50% threshold
	state := cb.State()
	if state != StateClosed {
		t.Fatalf("expected StateClosed (old failures expired), got %s", state)
	}
}

func TestStateChangeCallback(t *testing.T) {
	cb := New(defaultConfig())

	var transitions []struct{ from, to State }
	var mu sync.Mutex

	cb.OnStateChange(func(from, to State) {
		mu.Lock()
		defer mu.Unlock()
		transitions = append(transitions, struct{ from, to State }{from, to})
	})

	// Trip: Closed → Open
	for i := 0; i < 5; i++ {
		cb.Allow()
		cb.RecordFailure()
	}

	// Wait and probe: Open → HalfOpen
	time.Sleep(600 * time.Millisecond)
	cb.Allow()

	// Succeed: HalfOpen → Closed
	cb.RecordSuccess()

	mu.Lock()
	defer mu.Unlock()

	if len(transitions) != 3 {
		t.Fatalf("expected 3 transitions, got %d: %v", len(transitions), transitions)
	}

	expected := []struct{ from, to State }{
		{StateClosed, StateOpen},
		{StateOpen, StateHalfOpen},
		{StateHalfOpen, StateClosed},
	}

	for i, tr := range transitions {
		if tr.from != expected[i].from || tr.to != expected[i].to {
			t.Errorf("transition %d: expected %s→%s, got %s→%s",
				i, expected[i].from, expected[i].to, tr.from, tr.to)
		}
	}
}

func TestManualTripAndReset(t *testing.T) {
	cb := New(defaultConfig())

	cb.ManualTrip()
	if cb.State() != StateOpen {
		t.Fatalf("expected StateOpen after ManualTrip, got %s", cb.State())
	}

	cb.ManualReset()
	if cb.State() != StateClosed {
		t.Fatalf("expected StateClosed after ManualReset, got %s", cb.State())
	}
}

func TestConcurrencySafety(t *testing.T) {
	cb := New(defaultConfig())

	var wg sync.WaitGroup
	workers := 100
	requestsPerWorker := 50

	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(id int) {
			defer wg.Done()
			for j := 0; j < requestsPerWorker; j++ {
				allowed, _ := cb.Allow()
				if allowed {
					if j%3 == 0 {
						cb.RecordFailure()
					} else {
						cb.RecordSuccess()
					}
				}
			}
		}(i)
	}

	wg.Wait()

	// Just verify it didn't panic or deadlock
	state := cb.State()
	t.Logf("Final state after concurrent test: %s", state)
}
