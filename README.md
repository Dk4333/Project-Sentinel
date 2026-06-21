# Project Sentinel

A high-performance **API Multiplexer** with a custom **Circuit Breaker**, real-time **"War Room" dashboard**, and **chaos-tested infrastructure**.

Sentinel sits between incoming client requests and downstream APIs. It routes traffic to a Primary API, and if that API becomes unresponsive or fails, it instantly trips a circuit breaker and reroutes traffic to a Secondary (Fallback) API — without dropping the client's request.

## Architecture

```mermaid
graph LR
    Client -->|HTTP| Sentinel
    Sentinel -->|Circuit Closed| Toxiproxy
    Toxiproxy -->|Proxy| PrimaryAPI[Primary API :8081]
    Sentinel -->|Circuit Open| SecondaryAPI[Secondary API :8082]
    Sentinel -->|WebSocket| Dashboard[React Dashboard]
    
    style Sentinel fill:#1a1f2e,stroke:#00f0ff,color:#e2e8f0
    style PrimaryAPI fill:#1a1f2e,stroke:#00e676,color:#e2e8f0
    style SecondaryAPI fill:#1a1f2e,stroke:#ffb347,color:#e2e8f0
    style Toxiproxy fill:#1a1f2e,stroke:#ff3b3b,color:#e2e8f0
```

**Request flow:**

1. Client sends a request to Sentinel (port 80 via Nginx, proxied to port 8080).
2. Sentinel checks the circuit breaker state.
3. If **Closed**: forwards to Primary API (through Toxiproxy) with a **200ms context timeout**. On success, returns the response. On failure/timeout, records the failure and falls back to Secondary.
4. If **Open**: routes directly to Secondary API (skips Primary entirely).
5. If **Half-Open**: allows exactly one probe request to Primary. All other concurrent requests go to Secondary.

## Quick Start

```bash
# Clone and start everything
git clone https://github.com/deepakojha/project-sentinel.git
cd project-sentinel

# Build and start all services
docker compose up --build

# Open the War Room dashboard
open http://localhost
```

That's it. The dashboard will show "DISCONNECTED" until traffic starts flowing. Use the load generator to drive traffic:

```bash
# In a separate terminal — start load generation
docker compose run loadgen
```

## Triggering the Chaos Test

This is the core demo. It proves the circuit breaker works under hostile conditions.

```bash
# 1. Make sure the stack is running
docker compose up --build

# 2. Open the dashboard
open http://localhost

# 3. Start the load generator (separate terminal)
docker compose run loadgen

# 4. Watch the dashboard — traffic flows to Primary (green), RPS chart shows data

# 5. Inject chaos (another terminal)
./chaos/inject.sh

# This adds:
#   - 500ms latency (exceeds the 200ms timeout → triggers failures)
#   - 20% connection resets (simulates dropped connections)

# 6. Watch the dashboard:
#   - Circuit breaker transitions to OPEN (red)
#   - Traffic flow animation switches to Secondary path
#   - RPS chart shows a brief dip, then recovery
#   - Stats panel shows fallback requests incrementing

# 7. Remove the chaos
./chaos/reset.sh

# 8. Watch recovery:
#   - Circuit breaker goes to HALF-OPEN (amber) — sends a probe to Primary
#   - Probe succeeds → transitions back to CLOSED (green)
#   - Traffic flow returns to Primary path
```

## Architecture Decisions

### Circuit Breaker Design

The circuit breaker uses a **sliding time window** with configurable bucket granularity (default: 10 buckets of 1 second each = 10-second window). This is more accurate than a simple counter because old failures naturally expire — a burst of errors 15 seconds ago doesn't keep the circuit open forever.

**State transitions:**

```
Closed ──(failure rate > 50%)──▶ Open
  ▲                                │
  │                         (15s timer expires)
  │                                ▼
  └──(probe succeeds)──── Half-Open
                          (probe fails) ──▶ Open
```

Key design choice: in **Half-Open** state, exactly **one probe request** is allowed through to the Primary. All other concurrent requests are routed to Secondary. This prevents "flapping" — if multiple probes hit a still-failing Primary, they'd all fail and we'd get caught in an Open/Half-Open loop.

All state is protected by a single `sync.Mutex`. This is simpler to reason about than mixing atomic operations with mutexes, and at our scale (hundreds of RPS, not millions) the performance is more than sufficient.

### Proxy Handler Design

The proxy is a plain `http.HandlerFunc` — the most basic Go web pattern. For each request:

1. **Acquire semaphore** — a buffered channel of size 500 that limits concurrent goroutines.
2. **Buffer the request body** — `io.ReadAll` into a `[]byte` before any upstream attempt. This is critical: if the Primary times out at 200ms, the body stream is in an indeterminate state and can't be replayed to the Secondary. By buffering upfront, we create a fresh `bytes.NewReader` for each attempt.
3. **Check circuit breaker** → try Primary with `context.WithTimeout(ctx, 200ms)` → on failure, fall through to Secondary.

No custom `http.RoundTripper`, no `httputil.ReverseProxy` — just straightforward request forwarding with `http.Client.Do()`.

### React Rendering Strategy

The backend sends metrics via WebSocket at 10 updates/second. If we used React state (`useState`) for this data, every update would trigger a re-render cascade across all components — the browser would freeze.

Instead, the dashboard uses an **imperative update pattern**:

- `useWebSocket` hook exposes a `subscribe(callback)` function.
- Components register callbacks that receive data directly.
- Inside callbacks, components update the DOM imperatively via `useRef` (e.g., `ref.current.textContent = value`).
- React only re-renders for structural changes (like circuit state changing from "closed" to "open").
- The RPS chart uses raw `<canvas>` with `requestAnimationFrame` — zero React involvement in the rendering loop.

This keeps the UI smooth even at high data rates.

## Configuration

All settings are configurable via environment variables:

| Variable | Default | Description |
|---|---|---|
| `PRIMARY_URL` | `http://toxiproxy:18081` | Primary API URL (through Toxiproxy) |
| `SECONDARY_URL` | `http://secondary-api:8082` | Fallback API URL |
| `LISTEN_ADDR` | `:8080` | Sentinel listen address |
| `REQUEST_TIMEOUT` | `200ms` | Context timeout for Primary API requests |
| `CB_FAILURE_THRESHOLD` | `0.5` | Failure rate to trip circuit (0.0–1.0) |
| `CB_MIN_REQUESTS` | `5` | Minimum requests before evaluating threshold |
| `CB_OPEN_DURATION` | `15s` | How long circuit stays Open before probing |
| `CB_WINDOW_SIZE` | `10s` | Sliding window duration |
| `CB_NUM_BUCKETS` | `10` | Number of buckets in the sliding window |
| `MAX_CONCURRENT_REQUESTS` | `500` | Semaphore size (max in-flight requests) |

## Memory Management (128MB Constraint)

The Go backend runs in a Docker container with a hard memory limit of **128MB**. Three mechanisms keep it under this limit:

1. **Semaphore (bounded concurrency)**: A buffered channel of size `MAX_CONCURRENT_REQUESTS` (default 500) caps the number of in-flight goroutines. Each goroutine holds a request body in memory, so bounding goroutines bounds total memory. Requests that exceed the limit get a `503 Service Unavailable` immediately.

2. **Shared HTTP client with connection pooling**: A single `http.Client` with `http.Transport` settings (`MaxIdleConns: 100`, `MaxIdleConnsPerHost: 50`) reuses TCP connections instead of creating new ones per request.

3. **No unbounded buffers**: Request bodies are read with `io.ReadAll` into plain `[]byte` slices. Go's garbage collector reclaims these after the request completes. The telemetry collector uses a fixed-size ring buffer (1000 entries) for latency tracking.

To verify: run `docker stats sentinel-backend` during a load test and confirm memory stays under 128MB.

## API Endpoints

| Endpoint | Method | Description |
|---|---|---|
| `/*` | ANY | Proxy — routes through circuit breaker to Primary/Secondary |
| `/ws` | GET | WebSocket — streams metrics at 100ms intervals |
| `/api/health` | GET | Health check with circuit state |
| `/api/metrics` | GET | One-shot metrics snapshot (for debugging) |
| `/api/circuit` | POST | Manual circuit control: `{"action": "trip"}` or `{"action": "reset"}` |

## Project Structure

```
Project Sentinel/
├── backend/
│   ├── cmd/
│   │   ├── sentinel/main.go          # Application entry point
│   │   └── loadgen/main.go           # Load generator tool
│   ├── internal/
│   │   ├── circuitbreaker/
│   │   │   ├── breaker.go            # Circuit breaker state machine
│   │   │   ├── breaker_test.go       # Unit tests (run with -race)
│   │   │   └── window.go             # Sliding window counter
│   │   ├── proxy/
│   │   │   └── handler.go            # Proxy handler with fallback
│   │   ├── telemetry/
│   │   │   ├── collector.go          # Metrics aggregation
│   │   │   └── websocket.go          # WebSocket hub + broadcast
│   │   └── config/
│   │       └── config.go             # Environment-based configuration
│   ├── Dockerfile                    # Multi-stage build (~15MB image)
│   ├── go.mod
│   └── go.sum
├── frontend/
│   ├── src/
│   │   ├── App.jsx                   # Main dashboard layout
│   │   ├── index.css                 # Dark "Command Center" theme
│   │   ├── hooks/
│   │   │   └── useWebSocket.js       # WebSocket with subscribe pattern
│   │   └── components/
│   │       ├── CircuitState.jsx      # Visual state machine
│   │       ├── TrafficFlow.jsx       # Animated SVG traffic diagram
│   │       ├── RpsChart.jsx          # Canvas-based live RPS chart
│   │       └── StatsPanel.jsx        # Numeric metrics display
│   ├── Dockerfile                    # Multi-stage: Vite build + Nginx
│   ├── nginx.conf                    # Reverse proxy configuration
│   └── ...
├── dummy-apis/
│   ├── primary.go                    # Primary API (port 8081)
│   ├── secondary.go                  # Secondary API (port 8082)
│   └── Dockerfile                    # Shared, build-arg selects binary
├── chaos/
│   ├── setup.sh                      # Create Toxiproxy proxy definition
│   ├── inject.sh                     # Add 500ms latency + 20% reset
│   └── reset.sh                      # Remove all toxics
├── docker-compose.yml                # Full stack orchestration
└── README.md
```

## Running Tests

```bash
# Circuit breaker unit tests with race detector
cd backend && go test ./internal/circuitbreaker/ -v -race

# Verify memory under load
docker compose up --build -d
docker compose run loadgen -duration=60s -concurrency=100 -rps=200
docker stats sentinel-backend  # Watch memory — should stay under 128MB
```

## Future Improvements

These are optimizations that would matter at much higher scale (10,000+ RPS):

- **`sync.Pool`** for request body buffers — reuse allocated byte slices instead of relying on GC.
- **Atomic reads** for circuit breaker state — lock-free state checks on the hot path, with mutex only for state transitions.
- **Custom `http.RoundTripper`** — tighter integration with `httputil.ReverseProxy` for zero-copy response streaming.
- **Structured logging** with levels (debug/info/warn/error) instead of `log.Printf`.
- **Prometheus metrics** endpoint for production monitoring integration.

## Tech Stack

- **Backend**: Go 1.23 (standard library + gorilla/websocket)
- **Frontend**: React 18, Vite, Canvas 2D API
- **Infrastructure**: Docker, Docker Compose, Nginx, Toxiproxy
- **Chaos Testing**: Toxiproxy (latency injection + connection resets)
