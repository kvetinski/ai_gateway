# Testing and troubleshooting

Run commands from the repository root. Keep `GATEWAY_MODE=demo` for synthetic tests. No hosted key is needed. If you changed the client keys, export the same `GATEWAY_KEYS` value in the shell running the tests.

## Test without containers

Install Go 1.26, a C compiler for the race detector, Git, Make and Python 3. The Go tests start loopback HTTP fixtures. The first run downloads Go modules.

```sh
go vet ./...
make test
make docs-check
```

`make test` includes the Go integration suite and Python tests for outage measurements and cleanup commands. The cleanup tests run Make in a temporary directory with stand-ins for Docker, kubectl, kind and Terraform. Use `make integration` to rerun the Go HTTP integration tests without the test cache. `make profile` runs an isolated Go benchmark and writes `reports/profile.txt`.

The [GitHub Actions workflow](../.github/workflows/ci.yml) runs these checks on pushes and pull requests, except for profiling. Its second job builds the application images, starts the mock stack, ingests the corpus and runs deterministic evaluation and SDK checks. It uploads only the two evaluation reports. Live Qwen generation and the kind rollout are local tests.

## Test the running stack

Install Docker with Compose v2. The demo publishes loopback ports 8080 (gateway), 18081 and 18082 (mock controls), 3000 (Grafana), 9090 (Prometheus) and 16686 (Jaeger). `make bootstrap` downloads Go modules and checks Compose if you have both tools installed.

```sh
make up
make ingest
make smoke-test
make eval
```

`make up` builds the images, recreates the application services and waits for the gateway. `make wait-ready` repeats just the readiness check. Ingestion indexes the bundled Markdown. The smoke test checks health, an invalid key, JSON and streaming responses, accounting and MCP search.

The [evaluation suite](../evals/README.md) writes `reports/eval.json` and `reports/eval.md`. For the live Qwen checks, run `make models` and then `make eval-live`. See `reports/live.md` for per-group scores and misses.

### Python SDK

The optional SDK tests use a separate Python environment. With the Compose stack running and the runbooks ingested, run the following on Linux or macOS.

```sh
python3.12 -m venv .venv
. .venv/bin/activate
python -m pip install openai==1.109.1
python tests/e2e/smoke.py --sdk
```

After `make models`, add `--local` to exercise Ollama with both JSON and streaming responses. The [SDK example](usage.md#python-sdk) uses the same client settings.

## Reproduce a failure

1. Open the [provider dashboard](http://localhost:3000/d/aig-providers/provider-health) with a five-minute time range.
2. Run `make demo-failover`. Four k6 clients send requests while the runner changes the primary mock to HTTP 503. The runner checks that the secondary responds, the circuit opens and primary traffic resumes after cooldown.
3. In [Jaeger](http://localhost:16686), search the `gateway` service for a trace with two `provider.attempt` spans. Look for a 503 followed by a 200. The runner saves a compact trace in `reports/failover.json`.
4. Check `reports/outage.json` for each [measurement window](benchmarks.md). Raw k6 output is in `reports/outage-k6.txt`. In [Prometheus](http://localhost:9090), inspect `gateway_circuit_open` and `gateway_failovers_total`.

`make record` repeats the outage with a longer k6 run, MCP search and local Qwen generation. It requires `make models` and writes an asciicast to `reports/walkthrough.cast`. Replay with `asciinema play reports/walkthrough.cast`. The [published MP4](demo/walkthrough.mp4) was rendered separately.

### Dashboards

| View | What to check |
|---|---|
| [Gateway overview](demo/overview.png) | Received requests, active chats, success among completed chats and latency |
| [Provider health](demo/providers.png) | Status codes, circuit state, retries and failovers |
| [AI processing](demo/ai.png) | Redaction counts, retrieval, embedding and first-token timing |
| [Token economics](demo/cost.png) | Tokens per provider, unreported usage and estimated hosted charges |

For more traffic, `make load-test` runs k6 with ten clients for 30 seconds. `make benchmark` runs separate tests with 10, 50 and 100 clients. Run one test at a time and allow the per-key rate limit to refill between runs. Both commands use the mock-only aliases.

## Troubleshooting

| Symptom | Check |
|---|---|
| Gateway readiness timeout | Run `docker compose ps` and `docker compose logs --tail=80 gateway db ai`. Check the first build completed and the published ports are free |
| Mock alias unavailable | Check `GET /v1/models` with the correct client key. Restore demo mode and run `make up` to replace an old or real-mode container |
| No runbook hits | Run `make ingest`. After editing the corpus, rebuild and recreate with `make up` first |
| Local model unavailable | Run `docker compose exec -T ollama ollama list`. Use `make models` if Qwen is missing |
| HTTP 429 under load | Stop other clients and allow the key's token bucket to refill |
| Missing trace | Inspect `docker compose logs --tail=80 collector jaeger gateway` and check the search time range |

If a demo is interrupted, clear the primary mock fault and allow 30 seconds for circuit cooldown. The mock control accepts `status`, `delay_ms` and `interrupt` on the primary port 18081 or the secondary port 18082.

```sh
curl -fsS http://127.0.0.1:18081/fault -H 'Content-Type: application/json' -d '{}'
```

## Check stop and restart

With the demo running, use this sequence to verify that Compose can resume with the same data. The second status check should show stopped containers. The kind pods stay running throughout.

```sh
make status
make stop
make status
make restart
make smoke-test
```

After `make down`, use `make up` to recreate the containers with the existing volumes. After `make clean` or `make clean-all`, run `make up` and `make ingest` again. Run `make models` if you need local generation. See [cleanup options](../README.md#stop-or-reset-the-demo) for what each command removes.

Treat `reports/` as private because the [kind workflow](../deployments/README.md) also stores cluster credentials there.
