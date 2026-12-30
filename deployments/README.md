# Local kind deployment

Run `make images kind-up infra-up deploy` from the repository root with Go, Docker Compose, kind, Helm, kubectl, Terraform and OpenSSL installed. The cluster runs two gateways, two mocks, one AI processor and PostgreSQL. Allow space for the CPU model images. Terraform installs monitoring in the same namespace and scrapes the individual gateway pods through the headless service.

The kubeconfig lives in `reports/kubeconfig`. Use `export KUBECONFIG="$PWD/reports/kubeconfig"` before running kubectl. Forward `kubectl -n ai-gateway port-forward svc/gateway 18080:8080` or use `svc/grafana 13000:3000`. The default client key is `demo-key`. Export GATEWAY_KEYS before the first deploy to choose different keys. The deployment script reuses the existing Kubernetes secret. Keep it with the database claim.

Run `bash deployments/cluster.sh --set-string ollamaURL=http://ollama.example:11434/v1` with an inference URL reachable from the cluster to enable local chat and RAG. The default kind demo exercises retrieval through MCP and inference through mocks.

Use `terraform -chdir=deployments/terraform destroy` before deleting this disposable cluster with `kind delete cluster --name ai-gateway --kubeconfig "$KUBECONFIG"`. Deleting the cluster destroys its database and logs. Keep state and kubeconfig local.
