package config

import (
	"os"
	"strconv"
	"time"
)

// Config holds all configurable parameters, read from environment variables.
type Config struct {
	PrimaryURL     string
	SecondaryURL   string
	ListenAddr     string
	RequestTimeout time.Duration

	// Circuit breaker settings
	CBWindowSize       time.Duration
	CBFailureThreshold float64
	CBMinRequests      int
	CBOpenDuration     time.Duration
	CBNumBuckets       int

	// Concurrency control
	MaxConcurrentRequests int
}

// Load reads configuration from environment variables with sensible defaults.
func Load() *Config {
	return &Config{
		PrimaryURL:            envStr("PRIMARY_URL", "http://toxiproxy:18081"),
		SecondaryURL:          envStr("SECONDARY_URL", "http://secondary-api:8082"),
		ListenAddr:            envStr("LISTEN_ADDR", ":8080"),
		RequestTimeout:        envDuration("REQUEST_TIMEOUT", 200*time.Millisecond),
		CBWindowSize:          envDuration("CB_WINDOW_SIZE", 10*time.Second),
		CBFailureThreshold:    envFloat("CB_FAILURE_THRESHOLD", 0.5),
		CBMinRequests:         envInt("CB_MIN_REQUESTS", 5),
		CBOpenDuration:        envDuration("CB_OPEN_DURATION", 15*time.Second),
		CBNumBuckets:          envInt("CB_NUM_BUCKETS", 10),
		MaxConcurrentRequests: envInt("MAX_CONCURRENT_REQUESTS", 500),
	}
}

func envStr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}

func envFloat(key string, fallback float64) float64 {
	if v := os.Getenv(key); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return f
		}
	}
	return fallback
}

func envDuration(key string, fallback time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return fallback
}
