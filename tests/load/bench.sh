#!/usr/bin/env bash
set -euo pipefail
mkdir -p reports
GATEWAY_KEYS=${GATEWAY_KEYS:-demo-key}
for users in 10 50 100; do
  docker compose run --rm -T --no-deps k6 run --quiet \
    -e VUS="$users" -e DURATION="${DURATION:-15s}" -e API_KEY="${GATEWAY_KEYS%%,*}" \
    /scripts/chat.js | tee "reports/k6-$users.txt"
done
