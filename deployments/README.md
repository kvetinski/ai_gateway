# Local deployment with kind

The `ai-gateway` cluster runs two gateway replicas, two mock providers, one AI processor and PostgreSQL with pgvector. The default installation supports the [MCP search tool](../docs/usage.md#search-runbooks-with-mcp) and mock chat. Local Qwen generation requires a separate Ollama endpoint that the pods can reach.

## Create a cluster

Use Docker with Compose v2, Make, Bash, kind, kubectl, Helm, Terraform 1.5 or newer and OpenSSL. Install Python 3 and curl to run the rollout test. Run from the repository root. This workflow creates a local cluster and writes its kubeconfig to the ignored `reports/` directory.

```sh
make images
make kind-up
export KUBECONFIG="$PWD/reports/kubeconfig"
kubectl config current-context
```

Confirm the context is `kind-ai-gateway`. The next commands install Prometheus, Grafana, Jaeger and the OpenTelemetry Collector with Terraform, then install the application chart with Helm and ingest runbooks. `make infra-up` runs Terraform with automatic approval against this local cluster.

```sh
make infra-up
make deploy
kubectl -n ai-gateway get pods
make kind-test
```

The deployment script creates a namespace-scoped Secret on the first run. Export `GATEWAY_KEYS` before that deployment if you want to replace the demo key. Subsequent deployments reuse the Secret and database claim. Keep the kubeconfig, Terraform state and credentials private.

`make kind-test` checks the cluster context, tests a gateway pod over loopback port 18080, restarts the gateway deployment, waits for two ready replicas and runs the test again. It requires port 18080 to be free. It checks both sides of the restart, without measuring requests during the rollout.

### Connect from the host

Run one port-forward per terminal after setting `KUBECONFIG` in each. The gateway is available at `http://127.0.0.1:18080` and Grafana at `http://127.0.0.1:13000`.

```sh
kubectl -n ai-gateway port-forward svc/gateway 18080:8080
```

```sh
kubectl -n ai-gateway port-forward svc/grafana 13000:3000
```

## Refresh an existing cluster

The charts use local `:dev` tags and `IfNotPresent`. Rebuild and load the updated images, then replace the pods so the new binaries and packaged runbooks are active before ingestion. These commands assume the default deployment is already running.

```sh
(
  set -e
  export KUBECONFIG="$PWD/reports/kubeconfig"
  test "$(kubectl config current-context)" = kind-ai-gateway
  make images
  kind load docker-image --name ai-gateway aig-ai:dev aig-gateway:dev
  for app in ai mock-a mock-b gateway; do
    kubectl -n ai-gateway rollout restart "deployment/$app"
    kubectl -n ai-gateway rollout status "deployment/$app" --timeout=5m
  done
  make deploy
  make kind-test
)
```

Reapply `make infra-up` after changing monitoring configuration. The headless metrics service lets Prometheus scrape each gateway separately.

### Enable local inference

Pull the configured Qwen model on an Ollama server accessible from the cluster. Pass its OpenAI-compatible base URL on each deployment that needs generation. For example, replace the sample hostname below with the address reachable from the pods.

```sh
bash deployments/cluster.sh --set-string ollamaURL=http://ollama.example:11434/v1
```

## Remove the disposable cluster

Use `make status` to inspect the local cluster. To remove only the Terraform monitoring release and keep the application running, use `make infra-down`. Restore monitoring with `make infra-up`.

**Cluster deletion removes the database and logs.** Save anything you need and stop any port-forwards. From the repository root, run the following command and type `kind-down` to confirm.

```sh
make kind-down
```

The command checks `reports/kubeconfig` for the `kind-ai-gateway` context and removes monitoring recorded in the default local Terraform workspace before deleting the cluster. If Terraform fails, the command stops and leaves the cluster available for troubleshooting. Compose stays intact. To remove both environments and the project images, use [`make clean-all`](../README.md#stop-or-reset-the-demo).
