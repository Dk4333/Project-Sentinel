#!/bin/bash
# setup.sh — Create Toxiproxy proxy definition for the primary API.
# Called by the toxiproxy-setup container on startup.
#
# This creates a transparent proxy:
#   Sentinel → toxiproxy:18081 (proxy listen) → primary-api:8081 (upstream)
#
# Toxiproxy admin API runs on port 8474 (separate from the proxy port).

set -e

TOXI_HOST="${TOXIPROXY_HOST:-toxiproxy}"

echo "[SETUP] Waiting for Toxiproxy to be ready..."
until curl -s "http://${TOXI_HOST}:8474/version" > /dev/null 2>&1; do
  sleep 0.5
done

echo "[SETUP] Creating proxy: primary-api (listen=0.0.0.0:18081 → upstream=primary-api:8081)"
curl -s -X POST "http://${TOXI_HOST}:8474/proxies" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "primary-api",
    "listen": "0.0.0.0:18081",
    "upstream": "primary-api:8081",
    "enabled": true
  }'

echo ""
echo "[SETUP] Toxiproxy proxy created successfully."
echo "[SETUP] Sentinel should connect to http://toxiproxy:18081"
