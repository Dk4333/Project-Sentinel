#!/bin/bash
# reset.sh — Remove all toxics from the primary API proxy.
#
# After running this, the primary API returns to normal.
# The circuit breaker will transition: Open → Half-Open → Closed.

set -e

TOXI_HOST="${TOXIPROXY_HOST:-localhost}"

echo "[CHAOS] Removing latency toxic..."
curl -s -X DELETE "http://${TOXI_HOST}:8474/proxies/primary-api/toxics/latency" || true

echo "[CHAOS] Removing reset_peer toxic..."
curl -s -X DELETE "http://${TOXI_HOST}:8474/proxies/primary-api/toxics/reset_peer" || true

echo "[CHAOS] All toxics removed. Primary API restored to healthy state."
echo "[CHAOS] Watch the dashboard — circuit breaker will recover through Half-Open → Closed."
