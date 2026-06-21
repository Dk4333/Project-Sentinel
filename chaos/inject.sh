#!/bin/bash
# inject.sh — Inject chaos into the primary API via Toxiproxy.
#
# Adds two toxics:
#   1. 500ms latency (will exceed the 200ms circuit breaker timeout)
#   2. 20% connection reset (simulates dropped connections)
#
# Run from host: ./chaos/inject.sh
# Run from container: TOXIPROXY_HOST=toxiproxy ./chaos/inject.sh

set -e

TOXI_HOST="${TOXIPROXY_HOST:-localhost}"

echo "[CHAOS] Injecting 500ms latency on primary API..."
curl -s -X POST "http://${TOXI_HOST}:8474/proxies/primary-api/toxics" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "latency",
    "type": "latency",
    "attributes": { "latency": 500 }
  }'

echo ""
echo "[CHAOS] Injecting 20% connection reset (simulating request failure)..."
curl -s -X POST "http://${TOXI_HOST}:8474/proxies/primary-api/toxics" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "reset_peer",
    "type": "reset_peer",
    "attributes": { "timeout": 0 },
    "toxicity": 0.2
  }'

echo ""
echo "[CHAOS] Toxics injected. Primary API is now degraded."
echo "[CHAOS] The 500ms latency will cause the circuit breaker to trip (200ms timeout)."
echo "[CHAOS] Watch the dashboard at http://localhost to see traffic reroute."
