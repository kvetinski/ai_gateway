# AI Gateway

A Go gateway for OpenAI-compatible text chat. It routes requests across providers, retries transient failures before streaming begins, and records token usage and estimated cost per attempt. A Python service redacts inputs and embeds operations runbooks for both a local Qwen assistant and a read-only MCP tool.

[Watch the three-minute demo](docs/demo/walkthrough.mp4) · [Architecture](docs/architecture.md) · [API and configuration](docs/usage.md) · [Benchmarks](docs/benchmarks.md) · [Evaluation](docs/demo/evaluation.md) · [Kubernetes](deployments/README.md)

## What happens when a provider fails?

In the recorded run, the primary mock returned HTTP 503 for 21.6 seconds. **All 537 k6 chats that started and finished during the fault completed successfully.** The [phase report](docs/demo/outage.json) covers 3,243 chats overall. The [trace](docs/demo/trace.png) shows one request that took 276 ms, including backoff between the failed primary attempt and the successful retry.

![Grafana shows mock A initially serving traffic, mock B taking over while the circuit is open, and mock A resuming after recovery](docs/demo/providers.png)

The top-left panel tracks successful requests to the primary in green (`mock-a 200`) and backup in orange (`mock-b 200`). The right panel shows the primary circuit opening for 30 seconds. These measurements use deterministic mocks. Local generation is evaluated [separately](docs/demo/evaluation.md).

## Run it locally

From the repository root, use Docker with Compose v2, Make and Python 3. The first build downloads CPU PyTorch, an English spaCy model and a MiniLM encoder. The default demo needs no hosted key or Qwen download. Use synthetic data on a trusted machine.

```sh
make up
make ingest
make smoke-test
```

The gateway waits for its database and AI processor. The smoke test checks authentication, JSON and streaming chat, usage accounting and MCP retrieval. It should report that all probes passed. If startup fails, check `docker compose ps` and `docker compose logs --tail=80 gateway db ai`.

Try a streaming request with the default local key. Expect `Mock response` and a final `[DONE]` event.

```sh
curl -fsSN http://127.0.0.1:8080/v1/chat/completions \
  -H 'Authorization: Bearer demo-key' \
  -H 'Content-Type: application/json' \
  -d '{"model":"mock-balanced","messages":[{"role":"user","content":"Hello"}],"stream":true}'
```

### Reproduce the outage

Open [Provider health](http://localhost:3000/d/aig-providers/provider-health) and run the following command. Allow about a minute, plus any time needed to pull k6.

```sh
make demo-failover
```

The script waits for successful traffic, injects a 503, verifies fallback and checks the recovery probe. See `reports/outage.json` for per-phase counts and `reports/failover.json` for the two-attempt trace. The [benchmark guide](docs/benchmarks.md) explains the 99% completion requirement.

### Ask a question about a runbook

After ingestion, download Qwen 2.5 1.5B into the Ollama volume. The assistant retrieves relevant passages from PostgreSQL with pgvector and uses local inference.

```sh
make models
curl -fsSi http://127.0.0.1:8080/v1/chat/completions \
  -H 'Authorization: Bearer demo-key' \
  -H 'Content-Type: application/json' \
  -d '{"model":"runbook-assistant","temperature":0,"messages":[{"role":"user","content":"How do I diagnose PostgreSQL connection exhaustion?"}]}'
```

Check the `X-Runbook-Sources` header for `pg-pool` and compare the answer with the [source](examples/runbooks/pg-pool.md). The model can omit citations or invent details. To inspect the evidence without generating an answer, call [the MCP tool](docs/usage.md#search-runbooks-with-mcp).

## Choose a route

| Model alias | Routing behavior |
|---|---|
| `mock-balanced` | Weighted round robin across mocks, 70% A and 30% B |
| `mock-reliable` | Prefer mock A, then fall back to mock B |
| `local` | Ollama only |
| `runbook-assistant` | Local retrieval and Ollama, with a fixed refusal for low similarity |
| `balanced` and `reliable` | Use the mock policies in demo mode. In real mode use the configured real providers |

The mock aliases are unavailable in real mode. With a hosted key, real routing can transmit redacted text externally and incur charges. Read [provider configuration](docs/usage.md#provider-configuration) before enabling it.

## Verify the project

| Command | Expected result |
|---|---|
| `make test` | Go race tests pass along with Python tests for outages and cleanup. Requires Go 1.26, a C compiler and Python 3 |
| `make docs-check` | Local Markdown links and documented Make targets resolve in a Git checkout |
| `make eval` | The ingested stack meets the [deterministic thresholds](evals/README.md) across 40 cases |
| `make eval-live` | The stack runs additional Qwen checks after `make models` |
| `make benchmark` | k6 runs with 10, 50 and 100 concurrent clients |

[Testing and troubleshooting](docs/testing.md) covers the SDK, fault controls, dashboards, profiling and local reports. [Deploy to kind](deployments/README.md) to exercise a rolling restart with two gateway replicas.

## Stop or reset the demo

Run `make help` for the command list and `make status` to see Compose containers and local kind pods. To shut down both environments while keeping your Compose database and model downloads, run `make down` followed by `make kind-down`. This deletes the cluster's separate database.

| Command | Effect |
|---|---|
| `make stop` | Stop Compose services and keep their containers |
| `make restart` | Restart existing Compose containers and wait for gateway readiness |
| `make down` | Remove Compose containers and the network. Keep PostgreSQL and Ollama volumes for the next `make up` |
| `make infra-down` | Remove Terraform monitoring and keep the kind application running |
| `make kind-down` | Remove monitoring, then delete the `ai-gateway` cluster and its database |
| `make clean` | Remove Compose containers, network, database and downloaded models. Keep kind |
| `make clean-all` | Run the `kind-down` and `clean` steps, then remove the local `aig-gateway:dev` and `aig-ai:dev` images |

**Before deleting data**, save anything you need. The last four commands show the planned changes and require the exact target name, such as `kind-down`. Press Enter to cancel. Shared third-party images and Docker build caches remain.

## Boundaries

This is a single-tenant development environment. Rate limits and circuit state are per process. Input redaction is approximate. The original Markdown is copied into the container image, and generated output is unfiltered. Keep the demo credentials, mock controls and monitoring interfaces private. See [security and privacy](SECURITY.md).

## License

The original code and documentation are available under the [MIT license](LICENSE). See [third-party components](THIRD_PARTY.md) for model licenses and demo credits.
