#!/usr/bin/env bash
set -euo pipefail
export KUBECONFIG="$PWD/reports/kubeconfig"
test "$(kubectl config current-context)" = kind-ai-gateway
check() {
  pod=$(kubectl -n ai-gateway get pods -l app=gateway --sort-by=.metadata.creationTimestamp -o name | tail -1)
  kubectl -n ai-gateway wait --for=condition=ready "$pod" --timeout=60s
  kubectl -n ai-gateway port-forward "$pod" 18080:8080 >reports/forward.log 2>&1 &
  pid=$!
  trap 'kill "$pid" 2>/dev/null || true' EXIT
  for i in {1..30}; do
    kill -0 "$pid"
    if curl -fsS -o /dev/null http://127.0.0.1:18080/readyz 2>/dev/null; then break; fi
    sleep 1
  done
  kill -0 "$pid"
  GATEWAY_URL=http://127.0.0.1:18080 python3 tests/e2e/smoke.py
  kill "$pid"
  wait "$pid" || true
  trap - EXIT
}
check
kubectl -n ai-gateway rollout restart deployment/gateway
kubectl -n ai-gateway rollout status deployment/gateway --timeout=180s
test "$(kubectl -n ai-gateway get deployment gateway -o jsonpath='{.status.readyReplicas}')" = 2
check
