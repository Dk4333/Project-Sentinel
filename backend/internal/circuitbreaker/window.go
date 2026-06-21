package circuitbreaker

import (
	"sync"
	"time"
)

// SlidingWindow tracks successes and failures over a rolling time window
// using time-bucketed counters. Thread-safe via sync.Mutex.
type SlidingWindow struct {
	mu         sync.Mutex
	buckets    []bucket
	windowSize time.Duration
	bucketSize time.Duration
	numBuckets int
}

type bucket struct {
	successes int
	failures  int
	startTime time.Time
}

// NewSlidingWindow creates a sliding window with the given size and bucket granularity.
// Example: windowSize=10s, numBuckets=10 → each bucket covers 1s.
func NewSlidingWindow(windowSize time.Duration, numBuckets int) *SlidingWindow {
	bucketSize := windowSize / time.Duration(numBuckets)
	buckets := make([]bucket, numBuckets)
	now := time.Now()
	for i := range buckets {
		buckets[i].startTime = now
	}

	return &SlidingWindow{
		buckets:    buckets,
		windowSize: windowSize,
		bucketSize: bucketSize,
		numBuckets: numBuckets,
	}
}

// currentBucketIndex returns the index of the current time bucket.
func (sw *SlidingWindow) currentBucketIndex() int {
	now := time.Now()
	elapsed := now.Sub(sw.buckets[0].startTime)
	idx := int(elapsed/sw.bucketSize) % sw.numBuckets
	return idx
}

// getCurrentBucket returns the current bucket, resetting it if it's stale.
func (sw *SlidingWindow) getCurrentBucket() *bucket {
	now := time.Now()
	idx := sw.currentBucketIndex()
	b := &sw.buckets[idx]

	// If the bucket is older than one bucket size, reset it
	if now.Sub(b.startTime) >= sw.bucketSize {
		b.successes = 0
		b.failures = 0
		b.startTime = now
	}

	return b
}

// cleanExpired resets any buckets that have fallen outside the window.
func (sw *SlidingWindow) cleanExpired() {
	now := time.Now()
	for i := range sw.buckets {
		if now.Sub(sw.buckets[i].startTime) >= sw.windowSize {
			sw.buckets[i].successes = 0
			sw.buckets[i].failures = 0
			sw.buckets[i].startTime = now
		}
	}
}

// RecordSuccess records a successful request in the current bucket.
func (sw *SlidingWindow) RecordSuccess() {
	sw.mu.Lock()
	defer sw.mu.Unlock()
	sw.cleanExpired()
	b := sw.getCurrentBucket()
	b.successes++
}

// RecordFailure records a failed request in the current bucket.
func (sw *SlidingWindow) RecordFailure() {
	sw.mu.Lock()
	defer sw.mu.Unlock()
	sw.cleanExpired()
	b := sw.getCurrentBucket()
	b.failures++
}

// FailureRate returns the failure percentage (0.0 to 1.0) across the active window.
// Returns 0.0 if there are no requests in the window.
func (sw *SlidingWindow) FailureRate() float64 {
	sw.mu.Lock()
	defer sw.mu.Unlock()
	sw.cleanExpired()

	var totalSuccess, totalFailure int
	for _, b := range sw.buckets {
		totalSuccess += b.successes
		totalFailure += b.failures
	}

	total := totalSuccess + totalFailure
	if total == 0 {
		return 0.0
	}

	return float64(totalFailure) / float64(total)
}

// TotalRequests returns the total number of requests in the active window.
func (sw *SlidingWindow) TotalRequests() int {
	sw.mu.Lock()
	defer sw.mu.Unlock()
	sw.cleanExpired()

	var total int
	for _, b := range sw.buckets {
		total += b.successes + b.failures
	}
	return total
}

// Failures returns the total number of failures in the active window.
func (sw *SlidingWindow) Failures() int {
	sw.mu.Lock()
	defer sw.mu.Unlock()
	sw.cleanExpired()

	var total int
	for _, b := range sw.buckets {
		total += b.failures
	}
	return total
}

// Successes returns the total number of successes in the active window.
func (sw *SlidingWindow) Successes() int {
	sw.mu.Lock()
	defer sw.mu.Unlock()
	sw.cleanExpired()

	var total int
	for _, b := range sw.buckets {
		total += b.successes
	}
	return total
}

// Reset clears all buckets.
func (sw *SlidingWindow) Reset() {
	sw.mu.Lock()
	defer sw.mu.Unlock()
	now := time.Now()
	for i := range sw.buckets {
		sw.buckets[i].successes = 0
		sw.buckets[i].failures = 0
		sw.buckets[i].startTime = now
	}
}
