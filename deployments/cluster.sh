#!/usr/bin/env bash
set -euo pipefail
export KUBECONFIG="$PWD/reports/kubeconfig"
test "$(kubectl config current-context)" = kind-ai-gateway
ns=ai-gateway
if ! kubectl get namespace "$ns" >/dev/null 2>&1; then kubectl create namespace "$ns"; fi
if ! kubectl -n "$ns" get secret gateway-credentials >/dev/null 2>&1; then
  printf 'password=%s\nkeys=%s\n' "$(openssl rand -hex 24)" "${GATEWAY_KEYS:-demo-key}" |
    kubectl -n "$ns" create secret generic gateway-credentials --from-env-file=/dev/stdin
fi
helm upgrade --install gateway deployments/helm/gateway -n "$ns" --wait --timeout 5m "$@"
kubectl -n "$ns" exec deployment/gateway -- /ingest
